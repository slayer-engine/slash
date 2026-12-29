package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/slayer-engine/scrith/slayerconfig"
)

const (
	queueVariable      = "SLAYER_QUEUE"
	azazelVariable     = "SLAYER_AZAZEL_BIN"
	renderHomeVariable = "SLAYER_RENDERS"
	renderLimit        = time.Hour
	statusInterval     = 2 * time.Second
	renderSnapshotFile = "source.yaml"
	renderReceiptFile  = "receipt.json"
)

var errNoRenderQueue = errors.New("no Azazel queue configured")

// renderQueue locates the Azazel client compatible with one ledger.
type renderQueue struct {
	root, binary, agent, renders string
	environment                  map[string]string
	// startupWindow is how long a submitted job waits for a worker,
	// pollEvery how often it looks while it waits, and statusEvery how
	// often wait asks the ledger; zero is the default of each.
	startupWindow, pollEvery, statusEvery time.Duration
}

// pollPeriod is the time between looks for a worker: the queue's own when
// one is set, and dispatchPoll otherwise.
func (queue renderQueue) pollPeriod() time.Duration {
	if queue.pollEvery > 0 {
		return queue.pollEvery
	}
	return dispatchPoll
}

// statusPeriod is the time between asks of the ledger: the queue's own
// when one is set, and statusInterval otherwise.
func (queue renderQueue) statusPeriod() time.Duration {
	if queue.statusEvery > 0 {
		return queue.statusEvery
	}
	return statusInterval
}

// queueRequest is the subset of the Azazel request needed for a draw.
type queueRequest struct {
	Agent          string            `json:"agent"`
	Key            string            `json:"key"`
	Command        string            `json:"command"`
	Args           []string          `json:"args"`
	Directory      string            `json:"directory"`
	Environment    map[string]string `json:"environment,omitempty"`
	Inputs         []string          `json:"inputs"`
	Lane           string            `json:"lane"`
	TimeoutSeconds int64             `json:"timeout_seconds"`
}

// renderReceipt is Azazel's acknowledgement and the job's later states.
type renderReceipt struct {
	Sequence uint64 `json:"sequence"`
	State    string `json:"state"`
	Held     string `json:"held"`
	Pause    string `json:"-"`
	Active   bool   `json:"-"`
	Request  struct {
		Key  string   `json:"key"`
		Args []string `json:"args"`
	} `json:"request"`
	Result struct {
		Reason string `json:"reason"`
	} `json:"result"`
}

// queuedPreview is how an existing rash caller receives a durable preview
// receipt when a worker still has the picture to draw.
type queuedPreview struct {
	receipt renderReceipt
	path    string
	warning error
}

// Error returns the preview receipt and any dispatch warning.
func (ack queuedPreview) Error() string {
	message := fmt.Sprintf("Azazel job %d %s. Picture when ready %s", ack.receipt.Sequence,
		ack.receipt.State, ack.path)
	if ack.warning != nil {
		return message + "\n" + ack.warning.Error()
	}
	if ack.receipt.State == "queued" && ack.receipt.Pause != "" {
		return message + "\n" + pausedDispatch(ack.receipt).Error()
	}
	return message
}

// setting follows Slayer's environment-over-config precedence, including
// when a caller explicitly clears the variable.
func setting(name, fallback string) string {
	if value, given := os.LookupEnv(name); given {
		return value
	}
	return fallback
}

// renderQueueFrom resolves the deployed binary once so a later symlink
// switch cannot change the client during a sequence of queue calls.
func renderQueueFrom(settings slayerconfig.Settings) (renderQueue, error) {
	renders := setting(renderHomeVariable, settings.Renders)
	root, explicit := os.LookupEnv(queueVariable)
	if !explicit {
		root = settings.Queue
		if root == "" && filepath.IsAbs(renders) {
			deployed := filepath.Join(renders, "applications", "azazel", "queue")
			info, err := os.Stat(deployed)
			switch {
			case err == nil && info.IsDir():
				root = deployed
			case err != nil && !os.IsNotExist(err):
				return renderQueue{}, err
			}
		}
	}
	if root == "" {
		return renderQueue{}, fmt.Errorf("%w, set %s or the queue key", errNoRenderQueue, queueVariable)
	}
	if !filepath.IsAbs(root) {
		return renderQueue{}, fmt.Errorf("set an absolute queue path with %s or the queue key", queueVariable)
	}
	binary := setting(azazelVariable, settings.AzazelBin)
	if binary == "" && filepath.IsAbs(renders) {
		binary = filepath.Join(renders, "applications", "azazel", "bin", "azazel")
	}
	if !filepath.IsAbs(binary) {
		return renderQueue{}, fmt.Errorf("set an absolute Azazel client path with %s or the azazel-bin key", azazelVariable)
	}
	resolved, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return renderQueue{}, fmt.Errorf("cannot open Azazel client %s: %w", binary, err)
	}
	team := setting("SLAYER_TEAM", settings.Team)
	agent := strings.Trim(ownerName(team), "-")
	if agent == "" {
		agent = "slash"
	}
	return renderQueue{root: root, binary: resolved, agent: agent,
		renders: renders, environment: renderEnvironment(settings)}, nil
}

// renderEnvironment carries Slayer's settings into another process.
func renderEnvironment(settings slayerconfig.Settings) map[string]string {
	values := map[string]string{}
	for name, fallback := range map[string]string{
		"SLAYER_SHELF": settings.Shelf, "SLAYER_CACHE": settings.Cache,
		"SLAYER_DATA": settings.Data, "SLAYER_SETS": settings.Sets,
		"SLAYER_TEAM": settings.Team, renderHomeVariable: settings.Renders,
	} {
		if value, given := os.LookupEnv(name); given {
			values[name] = value
		} else if fallback != "" {
			values[name] = fallback
		}
	}
	return values
}

// call runs the chosen client and returns the JSON it printed to stdout.
// The submit verb may acknowledge a job before a worker wake fails.
func (queue renderQueue) call(ctx context.Context, verb string, extra ...string) ([]byte, error) {
	out, _, err := queue.callReport(ctx, verb, extra...)
	return out, err
}

// callReport also retains the submit client's own startup notice.
func (queue renderQueue) callReport(ctx context.Context, verb string, extra ...string) ([]byte, string, error) {
	args := append([]string{verb, "--queue", queue.root}, extra...)
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, queue.binary, args...)
	cmd.Stderr = &stderr
	cmd.Env = rashChildEnvironment()
	out, err := cmd.Output()
	if err != nil {
		diagnostic := clip(stderr.String(), longestDrawOutput)
		err = fmt.Errorf("run Azazel %s: %w %s", verb, err, strings.TrimSpace(diagnostic))
	}
	return out, stderr.String(), err
}

// submit writes the checked snapshot and request beside its intended
// output. It preserves any acknowledgement even after a wake error.
func (queue renderQueue) submit(ctx context.Context, checkout string,
	draw renderSource, plan renderPlan, folder string) (renderReceipt, error) {
	environment, err := renderCPUEnvironment(queue.environment, plan)
	if err != nil {
		return renderReceipt{}, err
	}
	binary, err := checkoutSlayer(checkout)
	if err != nil {
		return renderReceipt{}, err
	}
	binary, err = pinQueuedRenderer(queue.root, binary)
	if err != nil {
		return renderReceipt{}, fmt.Errorf("pin queued renderer: %w", err)
	}
	snapshot := filepath.Join(folder, renderSnapshotFile)
	if err := os.WriteFile(snapshot, plan.source, fileMode); err != nil {
		return renderReceipt{}, err
	}
	args := []string{"draw", snapshot, "--source-path", draw.path, "--fresh"}
	request := queueRequest{Agent: queue.agent, Key: renderJobKey(folder),
		Command: binary, Args: append(args, plan.flags...), Directory: checkout,
		Environment: environment, Inputs: draw.renderInputs(snapshot),
		Lane: plan.lane, TimeoutSeconds: int64(renderLimit / time.Second)}
	// A request holds only strings, numbers and string maps, which
	// always encode.
	wire, _ := json.Marshal(request)
	path := filepath.Join(folder, "request.json")
	if err := os.WriteFile(path, wire, fileMode); err != nil {
		return renderReceipt{}, err
	}
	out, notices, callErr := queue.callReport(ctx, "submit", path)
	var receipt renderReceipt
	if err := json.Unmarshal(out, &receipt); err != nil || receipt.Sequence == 0 || receipt.State == "" {
		if callErr != nil {
			return renderReceipt{}, callErr
		}
		return renderReceipt{}, fmt.Errorf("no acknowledgement from Azazel submit")
	}
	type renderRecord struct {
		Job     json.RawMessage `json:"job"`
		Outputs []string        `json:"outputs"`
	}
	record, err := json.MarshalIndent(renderRecord{out, plan.outputs}, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(folder, renderReceiptFile), record, fileMode)
	}
	// An accepted submission can report a wake error while another
	// client's worker is already serving. Check the live queue first.
	active, dispatchErr := queue.activate(ctx, receipt, queue.wakeNotice(notices) || callErr != nil)
	if dispatchErr != nil {
		if err == nil && active.State == "queued" && active.Pause != "" {
			// Admission succeeded. The operator's hold belongs on the receipt.
			return active, nil
		}
		return active, errors.Join(err, callErr, dispatchErr)
	}
	return active, err
}

// renderJobKey derives an idempotency key from the render output directory.
func renderJobKey(folder string) string {
	return fmt.Sprintf("slash-%x", sha256.Sum256([]byte(folder)))
}

// status reads the requested job from the retained queue ledger.
func (queue renderQueue) status(ctx context.Context, sequence uint64) (renderReceipt, error) {
	out, err := queue.call(ctx, "status")
	if err != nil {
		return renderReceipt{}, err
	}
	return receiptFor(out, sequence)
}

// receiptFor selects one job. A missing sequence is distinct from a job
// that has a queued or failed state.
func receiptFor(out []byte, sequence uint64) (renderReceipt, error) {
	var status struct {
		Jobs   []renderReceipt `json:"jobs"`
		Paused string          `json:"paused"`
	}
	if err := json.Unmarshal(out, &status); err != nil {
		return renderReceipt{}, fmt.Errorf("read Azazel status: %w", err)
	}
	var receipt renderReceipt
	active := false
	for _, job := range status.Jobs {
		active = active || job.State == "running"
		if job.Sequence == sequence {
			receipt = job
		}
	}
	if receipt.Sequence != 0 {
		receipt.Active, receipt.Pause = active, status.Paused
		return receipt, nil
	}
	return renderReceipt{}, fmt.Errorf("no Azazel job numbered %d", sequence)
}

// wait follows one acknowledged job until it reaches a terminal state or
// the caller stops waiting. It neither starts workers nor cancels jobs.
func (queue renderQueue) wait(ctx context.Context, receipt renderReceipt) (renderReceipt, error) {
	ctx, stop := context.WithTimeout(ctx, renderLimit)
	defer stop()
	tick := time.NewTicker(queue.statusPeriod())
	defer tick.Stop()
	for receipt.State == "queued" || receipt.State == "running" {
		select {
		case <-ctx.Done():
			return receipt, fmt.Errorf("waiting for Azazel job %d: %w", receipt.Sequence, ctx.Err())
		case <-tick.C:
		}
		current, err := queue.status(ctx, receipt.Sequence)
		if err != nil {
			return receipt, err
		}
		if current.State == "queued" {
			if err := queue.dispatchProblem(current); err != nil {
				return current, err
			}
		}
		receipt = current
	}
	if receipt.State != "succeeded" {
		return receipt, fmt.Errorf("job %d in Azazel %s %s", receipt.Sequence,
			receipt.State, strings.TrimSpace(receipt.Result.Reason))
	}
	return receipt, nil
}

// Package model says what a model is to rash: something that answers
// one request against one state with one reply. It holds the replay
// model, which answers from recorded replies and needs no GPU.
package model

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/slayer-engine/slash/rash/contract"
)

// replayElapsed is the time every replayed reply took: none, since it
// was recorded and not asked for.
const replayElapsed time.Duration = 0

// newline ends each line of a replay source.
const newline = "\n"

// Request is one question to a model: a person's words, the state they
// are asked against, and the contract that says what an answer is.
type Request struct {
	agreement contract.Contract
	state     *contract.State
	words     string
}

// NewRequest makes the request. It refuses a nil contract, a nil state
// and words that are empty or only spaces.
func NewRequest(agreement contract.Contract, state *contract.State, words string) (*Request, error) {
	if agreement == nil {
		return nil, fmt.Errorf("rash/model: a request was made with no " +
			"contract, which was needed to say what an answer is")
	}
	if state == nil {
		return nil, fmt.Errorf("rash/model: a request was made with no " +
			"state, which was needed to ask against")
	}
	if strings.TrimSpace(words) == "" {
		return nil, fmt.Errorf("rash/model: a request was made with no " +
			"words, which were needed to say what is wanted")
	}
	return &Request{agreement: agreement, state: state, words: words}, nil
}

// Contract is the contract an answer is held to.
func (request *Request) Contract() contract.Contract {
	return request.agreement
}

// State is the state the request is asked against.
func (request *Request) State() *contract.State {
	return request.state
}

// Words is the person's request, as typed.
func (request *Request) Words() string {
	return request.words
}

// Reply is a model's answer before it is parsed: the raw bytes, which
// checkpoint gave them, and how long it took.
type Reply struct {
	raw        []byte
	checkpoint string
	elapsed    time.Duration
}

// NewReply makes the reply. It refuses an empty checkpoint name and a
// negative time.
func NewReply(raw []byte, checkpoint string, elapsed time.Duration) (*Reply, error) {
	if checkpoint == "" {
		return nil, fmt.Errorf("rash/model: a reply was made with no " +
			"checkpoint name, which was needed to say what answered")
	}
	if elapsed < 0 {
		return nil, fmt.Errorf("rash/model: a reply was made with a negative "+
			"time of %v, but a time of zero or more was needed", elapsed)
	}
	return &Reply{raw: slices.Clone(raw), checkpoint: checkpoint, elapsed: elapsed}, nil
}

// Raw is the answer's bytes, exactly as the model gave them.
func (reply *Reply) Raw() []byte {
	return slices.Clone(reply.raw)
}

// Checkpoint names what answered.
func (reply *Reply) Checkpoint() string {
	return reply.checkpoint
}

// Elapsed is how long the answer took.
func (reply *Reply) Elapsed() time.Duration {
	return reply.elapsed
}

// Model answers a request.
type Model interface {
	Answer(ctx context.Context, request *Request) (*Reply, error)
}

// ReplayCheckpoint is the checkpoint name of every replayed reply.
const ReplayCheckpoint = "replay"

// Replay is a model that answers from recorded replies. Its source is
// JSON lines, one recorded answer a line:
//
//	{"contract":"body-ratio","state":{...},"request":"words","reply":{...}}
//
// A request is matched on the contract's name, the state's hash and the
// exact words.
type Replay struct {
	replies map[string][]byte
}

// NewReplay reads the recorded replies in source. It refuses a line that
// is not such an object, and two lines that would answer the same
// request.
func NewReplay(source []byte) (*Replay, error) {
	replies := make(map[string][]byte)
	for index, line := range strings.Split(string(source), newline) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		number := index + 1
		found, err := parseLine(number, line)
		if err != nil {
			return nil, err
		}
		if _, twice := replies[found.key]; twice {
			return nil, fmt.Errorf("rash/model: line %d answers a request "+
				"that an earlier line answers, and each needs one answer", number)
		}
		replies[found.key] = found.reply
	}
	return &Replay{replies: replies}, nil
}

// Answer gives the recorded reply for request. It refuses a request it
// holds no reply for, saying so, and a context already done.
func (replay *Replay) Answer(ctx context.Context, request *Request) (*Reply, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("rash/model: the context was done before "+
			"the reply was looked up: %w", err)
	}
	if request == nil || request.agreement == nil || request.state == nil {
		return nil, fmt.Errorf("rash/model: a request with a contract, a " +
			"state and words was needed to look up a reply")
	}
	name, hash := request.agreement.Name(), request.state.Hash()
	raw, found := replay.replies[lookupKey(name, hash, request.words)]
	if !found {
		return nil, fmt.Errorf("rash/model: no recorded reply for contract "+
			"%q, state %s and words %q", name, hash, request.words)
	}
	return NewReply(raw, ReplayCheckpoint, replayElapsed)
}

// recorded is one line of a replay source, as it is written.
type recorded struct {
	Contract string         `json:"contract"`
	State    jsontext.Value `json:"state"`
	Request  string         `json:"request"`
	Reply    jsontext.Value `json:"reply"`
}

// entry is one recorded answer, ready to be looked up.
type entry struct {
	key   string
	reply []byte
}

// lookupKey joins the three things a request is matched on. The two
// quoted parts cannot run into each other or into the hash.
func lookupKey(name, hash, words string) string {
	return strconv.Quote(name) + " " + hash + " " + strconv.Quote(words)
}

// parseLine reads line, which is line number in the source, into an
// entry. The state is turned into a contract.State so that its hash is
// worked out as a live state's is.
func parseLine(number int, line string) (*entry, error) {
	var found recorded
	if err := json.Unmarshal([]byte(line), &found); err != nil {
		return nil, fmt.Errorf("rash/model: line %d is not a recorded "+
			"answer, which was needed: %w", number, err)
	}
	if found.Contract == "" || strings.TrimSpace(found.Request) == "" ||
		len(found.State) == 0 || len(found.Reply) == 0 {
		return nil, fmt.Errorf("rash/model: line %d lacks a contract, "+
			"a state, a request or a reply, and needs all four", number)
	}
	state, err := contract.NewState(found.State)
	if err != nil {
		return nil, fmt.Errorf("rash/model: line %d has a state that was "+
			"refused: %w", number, err)
	}
	key := lookupKey(found.Contract, state.Hash(), found.Request)
	return &entry{key: key, reply: slices.Clone(found.Reply)}, nil
}

package main

import (
	"fmt"
	"maps"
	"os"
	"strconv"

	"github.com/slayer-engine/scrith/slayerconfig"
)

const (
	cpuWorkersFlag    = "cpu-workers"
	cpuWorkerVariable = "SLAYER_CPU_WORKERS"
)

// renderCPUWorkers validates the requested CPU worker count.
func renderCPUWorkers(value string) (string, error) {
	count, err := strconv.Atoi(value)
	if err != nil || count < 1 || count > 1024 {
		return "", fmt.Errorf("CPU workers must be a whole number between 1 and 1024")
	}
	return strconv.Itoa(count), nil
}

// renderCPUEnvironment sets the CPU worker environment for the chosen render mode.
func renderCPUEnvironment(base map[string]string, plan renderPlan) (map[string]string, error) {
	switch plan.lane {
	case "tests", "render":
	default:
		return base, nil
	}
	value := plan.cpuWorkers
	if value == "" {
		var given bool
		value, given = os.LookupEnv(cpuWorkerVariable)
		if !given {
			preferences, err := slayerconfig.ReadRenderPreferences()
			if err != nil {
				return nil, err
			}
			value = preferences.CPUWorkers
		}
	}
	if value == "" {
		return base, nil
	}
	count, err := renderCPUWorkers(value)
	if err != nil {
		return nil, err
	}
	environment := maps.Clone(base)
	if environment == nil {
		environment = make(map[string]string, 1)
	}
	environment[cpuWorkerVariable] = count
	return environment, nil
}

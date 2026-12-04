package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cleanup, err := dcgm.Init(dcgm.Embedded)
	if err != nil {
		return err
	}
	defer cleanup()
	return readConfigurations(os.Stdout, dcgm.ConfigGet)
}

func readConfigurations(out io.Writer, get func(dcgm.GroupHandle, dcgm.ConfigType) ([]dcgm.GPUConfig, error)) error {
	var failures error
	for _, state := range []struct {
		kind dcgm.ConfigType
		name string
	}{
		{kind: dcgm.ConfigCurrentState, name: "current"},
		{kind: dcgm.ConfigTargetState, name: "target"},
	} {
		configs, readErr := get(dcgm.GroupAllGPUs(), state.kind)
		if readErr != nil {
			failures = errors.Join(failures, fmt.Errorf("read %s configuration: %w", state.name, readErr))
		}
		for i := range configs {
			if err := printConfiguration(out, state.name, &configs[i]); err != nil {
				return errors.Join(failures, fmt.Errorf("write configuration for GPU %d: %w", configs[i].GPU, err))
			}
		}
	}
	return failures
}

func printConfiguration(out io.Writer, state string, config *dcgm.GPUConfig) error {
	var line strings.Builder
	fmt.Fprintf(&line, "GPU %d %s configuration: ", config.GPU, state)
	if config.PowerLimit == nil {
		fmt.Fprint(&line, "power not set or unavailable")
	} else {
		fmt.Fprintf(&line, "power %d W", config.PowerLimit.Watts)
	}
	if config.MemoryClockHz != nil {
		fmt.Fprintf(&line, ", memory clock %d Hz", *config.MemoryClockHz)
	}
	if config.SMClockHz != nil {
		fmt.Fprintf(&line, ", SM clock %d Hz", *config.SMClockHz)
	}
	line.WriteByte('\n')
	_, err := io.WriteString(out, line.String())
	return err
}

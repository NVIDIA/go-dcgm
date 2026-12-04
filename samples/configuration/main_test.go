package main

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

func TestReadConfigurationsContinuesAfterError(t *testing.T) {
	currentErr := errors.New("read failed")
	targetErr := errors.New("read failed")
	var states []dcgm.ConfigType
	err := readConfigurations(io.Discard, func(_ dcgm.GroupHandle, kind dcgm.ConfigType) ([]dcgm.GPUConfig, error) {
		states = append(states, kind)
		if kind == dcgm.ConfigCurrentState {
			return nil, currentErr
		}
		return nil, targetErr
	})
	if len(states) != 2 || states[0] != dcgm.ConfigCurrentState || states[1] != dcgm.ConfigTargetState {
		t.Errorf("read states %v; want current followed by target", states)
	}
	if !errors.Is(err, currentErr) || !errors.Is(err, targetErr) {
		t.Fatalf("got error %v; want both read errors", err)
	}
	want := "read current configuration: read failed\nread target configuration: read failed"
	if err.Error() != want {
		t.Errorf("got error %q; want %q", err, want)
	}
}

func TestReadConfigurationsPrintsCurrentAndTargetValues(t *testing.T) {
	var output strings.Builder
	memoryHz, smHz := int64(8_700_000_000), int64(1_450_000_000)
	targetErr := errors.New("target response is partial")
	err := readConfigurations(&output, func(group dcgm.GroupHandle, state dcgm.ConfigType) ([]dcgm.GPUConfig, error) {
		if group != dcgm.GroupAllGPUs() {
			t.Fatalf("configuration group = %v, want all GPUs", group)
		}
		switch state {
		case dcgm.ConfigCurrentState:
			return []dcgm.GPUConfig{{
				GPU: 3, PowerLimit: &dcgm.ConfigPowerLimit{Watts: 225},
				MemoryClockHz: &memoryHz, SMClockHz: &smHz,
			}}, nil
		case dcgm.ConfigTargetState:
			return []dcgm.GPUConfig{{GPU: 3, SMClockHz: &smHz}, {GPU: 8}}, targetErr
		default:
			t.Fatalf("unexpected configuration state %v", state)
			return nil, nil
		}
	})
	if !errors.Is(err, targetErr) {
		t.Fatalf("read error = %v, want %v", err, targetErr)
	}
	want := "GPU 3 current configuration: power 225 W, memory clock 8700000000 Hz, SM clock 1450000000 Hz\n" +
		"GPU 3 target configuration: power not set or unavailable, SM clock 1450000000 Hz\n" +
		"GPU 8 target configuration: power not set or unavailable\n"
	if got := output.String(); got != want {
		t.Fatalf("configuration output = %q, want %q", got, want)
	}
}

type configurationOutputFailure struct{ error }

func (failure configurationOutputFailure) Write([]byte) (int, error) { return 0, failure.error }

func TestReadConfigurationsPreservesReadAndWriteErrors(t *testing.T) {
	readErr := errors.New("configuration response is partial")
	writeErr := errors.New("output failed")
	err := readConfigurations(configurationOutputFailure{writeErr}, func(_ dcgm.GroupHandle, kind dcgm.ConfigType) ([]dcgm.GPUConfig, error) {
		if kind == dcgm.ConfigTargetState {
			t.Fatal("read target configuration after output failed")
		}
		return []dcgm.GPUConfig{{GPU: 3}}, readErr
	})
	if !errors.Is(err, readErr) || !errors.Is(err, writeErr) {
		t.Fatalf("configuration error = %v, want both read and output errors", err)
	}
}

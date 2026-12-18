package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

// TestTopologyCells keeps peer links and the self marker under their GPU headers.
func TestTopologyCells(t *testing.T) {
	for _, test := range []struct {
		name  string
		gpus  []uint
		gpu   uint
		links []dcgm.P2PLink
		want  []string
	}{
		{
			name: "sparse IDs",
			gpus: []uint{1, 3},
			gpu:  1,
			links: []dcgm.P2PLink{
				{GPU: 3, Link: dcgm.TwoNVLINKLinks},
			},
			want: []string{"X", "NV2"},
		},
		{
			name: "reordered IDs and links",
			gpus: []uint{2, 0, 1},
			gpu:  0,
			links: []dcgm.P2PLink{
				{GPU: 1, Link: dcgm.P2PLinkHostBridge},
				{GPU: 2, Link: dcgm.P2PLinkCrossCPU},
			},
			want: []string{"SYS", "X", "PHB"},
		},
		{
			name: "missing peer and undisplayed peer",
			gpus: []uint{1, 3},
			gpu:  3,
			links: []dcgm.P2PLink{
				{GPU: 9, Link: dcgm.SingleNVLINKLink},
			},
			want: []string{"", "X"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := topologyCells(test.gpus, test.gpu, test.links)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("topologyCells() = %q, want %q", got, test.want)
			}
		})
	}
}

// TestFormatTopologyRow aligns actual header and data output, including multi-digit GPU IDs.
func TestFormatTopologyRow(t *testing.T) {
	got := formatTopologyRow("", []string{"GPU1", "GPU123"}, "CPUAffinity") +
		formatTopologyRow("GPU1", []string{"X", "NV2"}, "0-15")
	want := "                GPU1    GPU123  CPUAffinity\n" +
		"      GPU1         X       NV2  0-15\n"
	if got != want {
		t.Fatalf("topology table = %q, want %q", got, want)
	}
}

// TestCPUAffinityText prints the CPU set, or "N/A" when DCGM could not
// report the affinity.
func TestCPUAffinityText(t *testing.T) {
	for _, tc := range []struct {
		name     string
		affinity dcgm.Reading[string]
		want     string
	}{
		{name: "CPU set", affinity: dcgm.Reading[string]{Value: "{0,1}", State: dcgm.ValueOK}, want: "{0,1}"},
		{name: "not supported", affinity: dcgm.Reading[string]{State: dcgm.ValueNotSupported}, want: "N/A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := cpuAffinityText(tc.affinity); got != tc.want {
				t.Fatalf("cpuAffinityText() = %q, want %q", got, tc.want)
			}
		})
	}
}

type topologyTestCase struct {
	name, errorAt, wantError, wantCalls string
}

func TestRunTopology(t *testing.T) {
	for _, tc := range []topologyTestCase{
		{name: "sparse rows", wantCalls: "open discover links info links info close"},
		{name: "session unavailable", errorAt: "open", wantError: "initialize DCGM", wantCalls: "open"},
		{name: "discovery fails", errorAt: "discover", wantError: "discover supported GPUs", wantCalls: "open discover close"},
		{name: "topology unavailable", errorAt: "links", wantError: "read topology for GPU 9", wantCalls: "open discover links close"},
		{name: "device information unavailable", errorAt: "info", wantError: "read device information for GPU 9", wantCalls: "open discover links info close"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkTopologyCase(t, tc)
		})
	}
}

func checkTopologyCase(t *testing.T, tc topologyTestCase) {
	t.Helper()
	failure := errors.New("hostengine failure")
	var calls []string
	step := func(name string) error {
		calls = append(calls, name)
		if name == tc.errorAt {
			return failure
		}
		return nil
	}
	var out strings.Builder
	var linkIDs, infoIDs []uint
	links := map[uint][]dcgm.P2PLink{
		9: {{GPU: 2, Link: dcgm.TwoNVLINKLinks}},
		2: {{GPU: 9, Link: dcgm.P2PLinkHostBridge}},
	}
	affinity := map[uint]string{9: "16-31", 2: "0-15"}
	err := run(&out, func() (func(), error) {
		return func() { calls = append(calls, "close") }, step("open")
	}, func() ([]uint, error) {
		return []uint{9, 2}, step("discover")
	}, func(gpu uint) ([]dcgm.P2PLink, error) {
		linkIDs = append(linkIDs, gpu)
		return links[gpu], step("links")
	}, func(gpu uint) (dcgm.Device, error) {
		infoIDs = append(infoIDs, gpu)
		return dcgm.Device{CPUAffinityReading: dcgm.Reading[string]{Value: affinity[gpu], State: dcgm.ValueOK}}, step("info")
	})
	if got := strings.Join(calls, " "); got != tc.wantCalls {
		t.Fatalf("calls = %q, want %q", got, tc.wantCalls)
	}
	if tc.errorAt != "" {
		checkTopologyFailure(t, out.String(), err, failure, tc.wantError)
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	gpus := []uint{9, 2}
	if !reflect.DeepEqual(linkIDs, gpus) || !reflect.DeepEqual(infoIDs, gpus) {
		t.Fatalf("requested topology for %v and info for %v, want %v", linkIDs, infoIDs, gpus)
	}
	want := "                GPU9      GPU2  CPUAffinity\n" +
		"      GPU9         X       NV2  16-31\n" +
		"      GPU2       PHB         X  0-15\n" +
		"\nLegend:\n"
	if got := out.String(); !strings.HasPrefix(got, want) {
		t.Fatalf("output = %q, want it to start with %q", got, want)
	}
}

func checkTopologyFailure(t *testing.T, output string, err, failure error, wantError string) {
	t.Helper()
	if !errors.Is(err, failure) || !strings.Contains(err.Error(), wantError) {
		t.Fatalf("run error = %v, want %q wrapping %v", err, wantError, failure)
	}
	if strings.Contains(output, "Legend:") {
		t.Fatal("failed topology output includes the completion legend")
	}
}

type topologyOutputFailure struct{ error }

func (failure topologyOutputFailure) Write([]byte) (int, error) { return 0, failure.error }

func TestRunTopologyCleansUpWhenOutputFails(t *testing.T) {
	failure := errors.New("output failed")
	closed := false
	err := run(topologyOutputFailure{failure}, func() (func(), error) {
		return func() { closed = true }, nil
	}, func() ([]uint, error) {
		return []uint{9}, nil
	}, nil, nil)
	if !errors.Is(err, failure) || !closed {
		t.Fatalf("run error = %v, cleanup called = %t; want output error and cleanup", err, closed)
	}
}

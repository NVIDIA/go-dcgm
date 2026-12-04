package main

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

func TestDiagOutputUsesCurrentResults(t *testing.T) {
	results := dcgm.DiagResults{
		DCGMVersion:   "4.6.1",
		DriverVersion: "580.1",
		Entities: []dcgm.DiagEntity{{
			Entity:       dcgm.GroupEntityPair{EntityGroupId: dcgm.FE_GPU, EntityId: 0},
			SerialNumber: "GPU-SERIAL",
			SKUDeviceID:  "27B8",
		}},
		SystemErrors: []dcgm.DiagError{{
			Entity:  dcgm.GroupEntityPair{EntityGroupId: dcgm.FE_NONE},
			Code:    99,
			Message: "system failure",
		}},
		Tests: []dcgm.DiagTest{{
			Name:       "memory",
			PluginName: "memory",
			Category:   "Hardware",
			Status:     "pass",
			Results: []dcgm.DiagEntityResult{{
				Entity: dcgm.GroupEntityPair{EntityGroupId: dcgm.FE_GPU, EntityId: 0},
				Status: "pass",
			}},
			Errors: []dcgm.DiagError{{
				Entity:   dcgm.GroupEntityPair{EntityGroupId: dcgm.FE_NONE},
				Code:     42,
				Category: dcgm.DCGM_FR_EC_SOFTWARE_CONFIG,
				Severity: dcgm.DCGM_ERROR_CONFIG,
				Message:  "warning",
			}},
			Info: []dcgm.DiagInfo{{
				Entity:  dcgm.GroupEntityPair{EntityGroupId: dcgm.FE_NONE},
				Message: "global info",
			}, {
				Entity:  dcgm.GroupEntityPair{EntityGroupId: dcgm.FE_GPU, EntityId: 0},
				Message: "memory ok",
			}},
			AuxDataVersion: 1,
			AuxData:        `{"version":"1"}`,
		}},
	}

	var output strings.Builder
	if err := newDiagOutputTemplate().Execute(&output, results); err != nil {
		t.Fatalf("execute diagnostic output template: %v", err)
	}
	want := "DCGM 4.6.1\tDriver 580.1\n" +
		"Entity GPU 0\tSerial GPU-SERIAL\tSKU 27B8\n" +
		"System error\tcode=99\tcategory=0\tseverity=0\tsystem failure\n" +
		"[Hardware] memory\tpass\tPlugin memory\n" +
		"  Result GPU 0\tpass\n" +
		"  Error global\tcode=42\tcategory=3\tseverity=5\twarning\n" +
		"  Info global\tglobal info\n" +
		"  Info GPU 0\tmemory ok\n" +
		"  Auxiliary data\tversion=1\t{\"version\":\"1\"}\n"
	if got := output.String(); got != want {
		t.Fatalf("unexpected diagnostic output:\n%s\nwant:\n%s", got, want)
	}
}

func TestDiagnosticOptionsRequireNamedTest(t *testing.T) {
	for _, opts := range []diagOptions{{parameter: "memory.foo=1"}, {timeout: 90 * time.Second}} {
		if err := opts.validate(); err == nil || err.Error() != "-parameter and -timeout require -test" {
			t.Fatalf("options %+v returned %v", opts, err)
		}
	}
	if err := (diagOptions{testName: "memory", timeout: 90 * time.Second}).validate(); err != nil {
		t.Fatalf("named diagnostic options returned %v", err)
	}
}

func TestRunDiagnosticSelectsRequestAndCloses(t *testing.T) {
	for _, tc := range []struct {
		name, wantCalls string
		opts            diagOptions
		want            dcgm.DiagnosticRequest
	}{
		{name: "quick", wantCalls: "open quick close"},
		{name: "named defaults", wantCalls: "open named close", opts: diagOptions{testName: "memory"}, want: dcgm.DiagnosticRequest{TestNames: []string{"memory"}}},
		{
			name: "named with options", wantCalls: "open named close",
			opts: diagOptions{testName: "memory", parameter: "memory.foo=1", timeout: 90 * time.Second},
			want: dcgm.DiagnosticRequest{TestNames: []string{"memory"}, TestParameters: []string{"memory.foo=1"}, Timeout: 90 * time.Second},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkDiagnosticRequest(t, tc.opts, tc.want, tc.wantCalls)
		})
	}
}

func checkDiagnosticRequest(t *testing.T, opts diagOptions, wantRequest dcgm.DiagnosticRequest, wantCalls string) {
	t.Helper()
	var out strings.Builder
	var calls []string
	results := dcgm.DiagResults{DCGMVersion: "4.6.1", DriverVersion: "580.1"}
	err := run(&out, opts, func() (func(), error) {
		calls = append(calls, "open")
		return func() { calls = append(calls, "close") }, nil
	}, func(level dcgm.DiagType, group dcgm.GroupHandle) (dcgm.DiagResults, error) {
		calls = append(calls, "quick")
		if level != dcgm.DiagQuick || group != dcgm.GroupAllGPUs() {
			t.Fatalf("quick request = %v, %v, want quick level for all GPUs", level, group)
		}
		return results, nil
	}, func(req dcgm.DiagnosticRequest) (dcgm.DiagResults, error) {
		calls = append(calls, "named")
		if !reflect.DeepEqual(req, wantRequest) {
			t.Fatalf("named request = %#v, want %#v", req, wantRequest)
		}
		return results, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(calls, " "); got != wantCalls {
		t.Fatalf("diagnostic calls = %q, want %q", got, wantCalls)
	}
	if got, want := out.String(), "DCGM 4.6.1\tDriver 580.1\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

type diagnosticOutputFailure struct{ error }

func (failure diagnosticOutputFailure) Write([]byte) (int, error) { return 0, failure.error }

func TestRunDiagnosticPropagatesFailure(t *testing.T) {
	for _, tc := range []struct{ stage, wantCalls, wantError string }{
		{stage: "open", wantCalls: "open", wantError: "initialize DCGM"},
		{stage: "quick", wantCalls: "open quick close", wantError: "run quick diagnostic"},
		{stage: "named", wantCalls: "open named close", wantError: "run named diagnostic"},
		{stage: "output", wantCalls: "open quick close", wantError: "write diagnostic results"},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			checkDiagnosticFailure(t, tc.stage, tc.wantCalls, tc.wantError)
		})
	}
}

func checkDiagnosticFailure(t *testing.T, stage, wantCalls, wantError string) {
	t.Helper()
	failure := errors.New("diagnostics failure")
	var calls []string
	out := io.Discard
	if stage == "output" {
		out = diagnosticOutputFailure{failure}
	}
	var opts diagOptions
	if stage == "named" {
		opts.testName = "memory"
	}
	err := run(out, opts, func() (func(), error) {
		calls = append(calls, "open")
		if stage == "open" {
			return nil, failure
		}
		return func() { calls = append(calls, "close") }, nil
	}, func(dcgm.DiagType, dcgm.GroupHandle) (dcgm.DiagResults, error) {
		calls = append(calls, "quick")
		if stage == "quick" {
			return dcgm.DiagResults{}, failure
		}
		return dcgm.DiagResults{DCGMVersion: "4.6.1"}, nil
	}, func(dcgm.DiagnosticRequest) (dcgm.DiagResults, error) {
		calls = append(calls, "named")
		return dcgm.DiagResults{}, failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("run error = %v, want %v", err, failure)
	}
	if got := strings.Join(calls, " "); got != wantCalls {
		t.Fatalf("diagnostic calls = %q, want %q", got, wantCalls)
	}
	if !strings.Contains(err.Error(), wantError+":") {
		t.Fatalf("error = %q, want operation %q", err, wantError)
	}
}

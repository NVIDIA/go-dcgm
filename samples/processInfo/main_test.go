package main

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
	"github.com/stretchr/testify/require"
)

// TestRunWithOpsDestroysGroupBeforeShutdown checks that the same group is read
// and destroyed before shutdown.
func TestRunWithOpsDestroysGroupBeforeShutdown(t *testing.T) {
	group := dcgm.GroupAllGPUs()
	if group == (dcgm.GroupHandle{}) {
		t.Fatal("test group must differ from the zero value")
	}
	var readGroup, destroyedGroup dcgm.GroupHandle
	var events []string
	ops := processInfoOps{
		initSession: func() (func(), error) {
			events = append(events, "initialize")
			return func() { events = append(events, "shutdown") }, nil
		},
		watchPidFields: func() (dcgm.GroupHandle, error) {
			events = append(events, "watch")
			return group, nil
		},
		getProcessInfo: func(got dcgm.GroupHandle, _ uint) ([]dcgm.ProcessInfo, error) {
			events = append(events, "read")
			readGroup = got
			return nil, nil
		},
		destroyGroup: func(got dcgm.GroupHandle) error {
			events = append(events, "destroy")
			destroyedGroup = got
			return nil
		},
		wait: func(time.Duration) { events = append(events, "wait") },
		write: func(dcgm.ProcessInfo) error {
			events = append(events, "write")
			return nil
		},
	}

	if err := runWithOps(42, ops); err != nil {
		t.Fatalf("runWithOps returned an error: %v", err)
	}
	if readGroup != group {
		t.Errorf("read group = %+v, want acquired group %+v", readGroup, group)
	}
	if destroyedGroup != group {
		t.Errorf("destroyed group = %+v, want acquired group %+v", destroyedGroup, group)
	}
	if want := []string{"initialize", "watch", "wait", "read", "destroy", "shutdown"}; !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

// TestRunWithOpsReturnsOperationAndCleanupErrors checks that read and write
// failures remain discoverable with a release error.
func TestRunWithOpsReturnsOperationAndCleanupErrors(t *testing.T) {
	readErr := errors.New("read failed")
	writeErr := errors.New("write failed")
	cleanupErr := errors.New("cleanup failed")
	group := dcgm.GroupAllGPUs()
	tests := []struct {
		name           string
		readErr        error
		writeErr       error
		operationErr   error
		operationStage string
	}{
		{name: "read and cleanup", readErr: readErr, operationErr: readErr, operationStage: "get process info"},
		{name: "write and cleanup", writeErr: writeErr, operationErr: writeErr, operationStage: "write process info"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ops, calls := processInfoErrorOps(group, tt.readErr, tt.writeErr, cleanupErr)
			err := runWithOps(42, ops)
			require.ErrorIs(t, err, tt.operationErr)
			require.ErrorIs(t, err, cleanupErr)
			require.ErrorContains(t, err, tt.operationStage)
			require.Equal(t, 1, calls.destroyCalls)
			require.Equal(t, group, calls.readGroup)
			require.Equal(t, group, calls.destroyedGroup)
		})
	}
}

// TestRunWithOpsReturnsCleanupErrorAfterSuccess checks that release errors are
// returned after a successful query.
func TestRunWithOpsReturnsCleanupErrorAfterSuccess(t *testing.T) {
	group := dcgm.GroupAllGPUs()
	cleanupErr := errors.New("cleanup failed")
	ops, calls := processInfoErrorOps(group, nil, nil, cleanupErr)

	err := runWithOps(42, ops)
	require.ErrorIs(t, err, cleanupErr)
	require.ErrorContains(t, err, "destroy process-info group")
	require.Equal(t, 1, calls.destroyCalls)
	require.Equal(t, group, calls.readGroup)
	require.Equal(t, group, calls.destroyedGroup)
}

// processInfoTestCalls records which group the fake operations read and destroyed.
type processInfoTestCalls struct {
	readGroup      dcgm.GroupHandle
	destroyedGroup dcgm.GroupHandle
	destroyCalls   int
}

// processInfoErrorOps returns fake operations with configurable read, write, and cleanup errors.
func processInfoErrorOps(
	group dcgm.GroupHandle,
	readErr, writeErr, cleanupErr error,
) (processInfoOps, *processInfoTestCalls) {
	calls := &processInfoTestCalls{}
	ops := processInfoOps{
		initSession: func() (func(), error) { return func() {}, nil },
		watchPidFields: func() (dcgm.GroupHandle, error) {
			return group, nil
		},
		getProcessInfo: func(got dcgm.GroupHandle, _ uint) ([]dcgm.ProcessInfo, error) {
			calls.readGroup = got
			if readErr != nil {
				return nil, readErr
			}
			return []dcgm.ProcessInfo{{}}, nil
		},
		destroyGroup: func(got dcgm.GroupHandle) error {
			calls.destroyCalls++
			calls.destroyedGroup = got
			return cleanupErr
		},
		wait:  func(time.Duration) {},
		write: func(dcgm.ProcessInfo) error { return writeErr },
	}
	return ops, calls
}

// TestRunWithOpsWatchFailureSkipsGroupOperationsAndShutsDown checks that watch failure
// skips later group calls while still shutting down the session once.
func TestRunWithOpsWatchFailureSkipsGroupOperationsAndShutsDown(t *testing.T) {
	watchErr := errors.New("watch failed")
	var events []string
	ops := processInfoOps{
		initSession: func() (func(), error) {
			events = append(events, "initialize")
			return func() { events = append(events, "shutdown") }, nil
		},
		watchPidFields: func() (dcgm.GroupHandle, error) {
			events = append(events, "watch")
			return dcgm.GroupHandle{}, watchErr
		},
		getProcessInfo: func(dcgm.GroupHandle, uint) ([]dcgm.ProcessInfo, error) {
			events = append(events, "read")
			return nil, nil
		},
		destroyGroup: func(dcgm.GroupHandle) error {
			events = append(events, "destroy")
			return nil
		},
		wait:  func(time.Duration) {},
		write: func(dcgm.ProcessInfo) error { return nil },
	}

	err := runWithOps(42, ops)
	if !errors.Is(err, watchErr) {
		t.Fatalf("error %v does not retain watch failure", err)
	}
	if want := []string{"initialize", "watch", "shutdown"}; !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

// TestRunWithOpsInitFailureSkipsSessionOperations checks that failed initialization
// returns its cause without starting the watch or read operations.
func TestRunWithOpsInitFailureSkipsSessionOperations(t *testing.T) {
	initErr := errors.New("initialization failed")
	var events []string
	ops := processInfoOps{
		initSession: func() (func(), error) {
			events = append(events, "initialize")
			return nil, initErr
		},
		watchPidFields: func() (dcgm.GroupHandle, error) {
			events = append(events, "watch")
			return dcgm.GroupAllGPUs(), nil
		},
		getProcessInfo: func(dcgm.GroupHandle, uint) ([]dcgm.ProcessInfo, error) {
			events = append(events, "read")
			return nil, nil
		},
		destroyGroup: func(dcgm.GroupHandle) error {
			events = append(events, "destroy")
			return nil
		},
		wait:  func(time.Duration) {},
		write: func(dcgm.ProcessInfo) error { return nil },
	}

	err := runWithOps(42, ops)
	if !errors.Is(err, initErr) {
		t.Fatalf("error %v does not retain initialization failure", err)
	}
	if want := []string{"initialize"}; !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

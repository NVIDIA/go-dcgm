/*
 * Copyright (c) 2026, NVIDIA CORPORATION.  All rights reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package dcgm

import (
	"errors"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// TestInitDCGMWithCalls checks session selection and initialization failures with mocked calls.
func TestInitDCGMWithCalls(t *testing.T) {
	loadErr := errors.New("load failed")
	startErr := errors.New("start failed")
	connectErr := errors.New("connect failed")
	tests := []struct {
		name  string
		mode  mode
		args  []string
		setup func(*MockSessionCalls)
		want  error
	}{
		{
			name: "embedded success", mode: Embedded,
			setup: func(m *MockSessionCalls) {
				gomock.InOrder(
					m.EXPECT().loadLibrary().Return(nil),
					m.EXPECT().startEmbedded().Return(nil),
				)
			},
		},
		{
			name: "load failure", mode: Embedded, want: loadErr,
			setup: func(m *MockSessionCalls) { m.EXPECT().loadLibrary().Return(loadErr) },
		},
		{
			name: "embedded startup failure", mode: Embedded, want: startErr,
			setup: func(m *MockSessionCalls) {
				gomock.InOrder(
					m.EXPECT().loadLibrary().Return(nil),
					m.EXPECT().startEmbedded().Return(startErr),
					m.EXPECT().closeLibrary(),
				)
			},
		},
		{
			name: "standalone connection failure", mode: Standalone,
			args: []string{"localhost", "0"}, want: connectErr,
			setup: func(m *MockSessionCalls) {
				gomock.InOrder(
					m.EXPECT().loadLibrary().Return(nil),
					m.EXPECT().connectStandalone("localhost", "0").Return(connectErr),
					m.EXPECT().closeLibrary(),
				)
			},
		},
		{
			name: "hostengine startup failure", mode: StartHostengine, want: startErr,
			setup: func(m *MockSessionCalls) {
				gomock.InOrder(
					m.EXPECT().loadLibrary().Return(nil),
					m.EXPECT().startHostengine().Return(startErr),
					m.EXPECT().closeLibrary(),
				)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldMode := stopMode
			t.Cleanup(func() { stopMode = oldMode })
			m := NewMockSessionCalls(gomock.NewController(t))
			tt.setup(m)
			err := initDCGMWithCalls(m, tt.mode, tt.args...)
			require.ErrorIs(t, err, tt.want)
			if tt.want == nil {
				require.Equal(t, tt.mode, stopMode)
			} else {
				require.Equal(t, oldMode, stopMode)
			}
		})
	}
}

// TestShutdownWithCallsClosesLibraryAfterStop checks library cleanup after each session stop.
func TestShutdownWithCallsClosesLibraryAfterStop(t *testing.T) {
	stopErr := errors.New("stop failed")
	for _, tt := range []struct {
		name string
		mode mode
		err  error
	}{
		{name: "embedded success", mode: Embedded},
		{name: "embedded stop failure", mode: Embedded, err: stopErr},
		{name: "standalone success", mode: Standalone},
		{name: "hostengine success", mode: StartHostengine},
	} {
		t.Run(tt.name, func(t *testing.T) {
			oldMode := stopMode
			stopMode = tt.mode
			t.Cleanup(func() { stopMode = oldMode })
			m := NewMockSessionCalls(gomock.NewController(t))
			var stop *gomock.Call
			switch tt.mode {
			case Embedded:
				stop = m.EXPECT().stopEmbedded().Return(tt.err)
			case Standalone:
				stop = m.EXPECT().disconnectStandalone().Return(tt.err)
			case StartHostengine:
				stop = m.EXPECT().stopHostengine().Return(tt.err)
			}
			m.EXPECT().closeLibrary().After(stop)
			require.ErrorIs(t, shutdownWithCalls(m), tt.err)
		})
	}
}

func TestNativeTeardownRunsEveryStageAndPreservesErrors(t *testing.T) {
	firstErr := &Error{msg: "first stage failed", Code: 1}
	secondErr := &Error{msg: "second stage failed", Code: 2}
	operations := []struct {
		name          string
		firstContext  string
		secondContext string
		call          func(func() error, func() error) error
	}{
		{
			name:          "embedded",
			firstContext:  "error stopping nv-hostengine",
			secondContext: "error shutting down DCGM",
			call:          stopEmbeddedWithCalls,
		},
		{
			name:          "standalone",
			firstContext:  "error disconnecting from nv-hostengine",
			secondContext: "error shutting down DCGM",
			call:          disconnectStandaloneWithCalls,
		},
	}
	failures := []struct {
		name      string
		firstErr  error
		secondErr error
	}{
		{name: "success"},
		{name: "first stage fails", firstErr: firstErr},
		{name: "second stage fails", secondErr: secondErr},
		{name: "both stages fail", firstErr: firstErr, secondErr: secondErr},
	}

	for _, operation := range operations {
		for _, failure := range failures {
			t.Run(operation.name+"/"+failure.name, func(t *testing.T) {
				var order []string
				err := operation.call(
					func() error {
						order = append(order, "first")
						return failure.firstErr
					},
					func() error {
						order = append(order, "second")
						return failure.secondErr
					},
				)

				require.Equal(t, []string{"first", "second"}, order)
				if failure.firstErr == nil && failure.secondErr == nil {
					require.NoError(t, err)
					return
				}

				if failure.firstErr != nil {
					require.ErrorContains(t, err, operation.firstContext)
				}
				if failure.secondErr != nil {
					require.ErrorContains(t, err, operation.secondContext)
				}

				if failure.firstErr != nil && failure.secondErr != nil {
					var joined interface{ Unwrap() []error }
					require.ErrorAs(t, err, &joined)
					require.Len(t, joined.Unwrap(), 2)
					for i, cause := range joined.Unwrap() {
						var nativeErr *Error
						require.ErrorAs(t, cause, &nativeErr)
						require.Equal(t, i+1, int(nativeErr.Code))
					}
					return
				}

				want := failure.firstErr
				if want == nil {
					want = failure.secondErr
				}
				var nativeErr *Error
				require.ErrorAs(t, err, &nativeErr)
				require.Same(t, want, nativeErr)
			})
		}
	}
}

func TestStandaloneConnectionArgsUsesV3ForSupportedConnectionStrings(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "vsock one arg", args: []string{"vsock://3:5555"}},
		{name: "vsock legacy socket flag ignored", args: []string{"vsock://3:5555", "0"}},
		{name: "uppercase vsock legacy socket flag ignored", args: []string{"VSOCK://3:5555", "0"}},
		{name: "tcp uri legacy socket flag ignored", args: []string{"tcp://127.0.0.1:5555", "0"}},
		{name: "uppercase tcp uri legacy socket flag ignored", args: []string{"TCP://127.0.0.1:5555", "0"}},
		{name: "unix uri legacy socket flag ignored", args: []string{"unix:///tmp/nv-hostengine", "1"}},
		{name: "uppercase unix uri legacy socket flag ignored", args: []string{"UNIX:///tmp/nv-hostengine", "1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := standaloneConnectionArgs(tt.args...)
			require.NoError(t, err)
			require.True(t, got.useV3)
			require.Equal(t, tt.args[0], got.address)
			require.Empty(t, got.socketFlag)
		})
	}
}

func TestStandaloneConnectionArgsPreservesLegacyV2Arguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "host port", args: []string{"127.0.0.1:5555", "0"}},
		{name: "bracketed ipv6 host port", args: []string{"[::1]:5555", "0"}},
		{name: "unix socket legacy flag", args: []string{"/tmp/nv-hostengine", "1"}},
		{name: "unsupported http uri with legacy socket flag", args: []string{"http://127.0.0.1:5555", "0"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := standaloneConnectionArgs(tt.args...)
			require.NoError(t, err)
			require.False(t, got.useV3)
			require.Equal(t, tt.args[0], got.address)
			require.Equal(t, tt.args[1], got.socketFlag)
		})
	}
}

func TestStandaloneConnectionArgsRejectsLegacyMissingSocketFlag(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no args", args: nil},
		{name: "raw host without socket flag", args: []string{"127.0.0.1:5555"}},
		{name: "unsupported http uri without socket flag", args: []string{"http://127.0.0.1:5555"}},
		{name: "unsupported https uri without socket flag", args: []string{"https://127.0.0.1:5555"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := standaloneConnectionArgs(tt.args...)
			require.Error(t, err)
			require.Contains(t, err.Error(), "missing dcgm address and / or port")
		})
	}
}

func TestConnectStandaloneV3ReturnsErrorWhenSymbolUnavailable(t *testing.T) {
	oldLibHandle := dcgmLibHandle
	dcgmLibHandle = nil
	t.Cleanup(func() {
		dcgmLibHandle = oldLibHandle
	})

	err := connectStandaloneV3("vsock://3:5555")

	require.Error(t, err)
	require.Contains(t, err.Error(), "dcgmConnect_v3 is not available in libdcgm.so.4")
	require.Contains(t, err.Error(), "DCGM connection strings require DCGM 4.5.0 or newer")
}

// TestLoadLibraryFileReportsLoaderReason checks that a library that can't be
// loaded clears the saved handle and gives a *LibraryLoadError carrying the
// dynamic loader's own reason.
func TestLoadLibraryFileReportsLoaderReason(t *testing.T) {
	const missing = "libdcgm-missing-for-test.so.4"

	oldLibHandle := dcgmLibHandle
	t.Cleanup(func() { dcgmLibHandle = oldLibHandle })
	dcgmLibHandle = unsafe.Pointer(&oldLibHandle) // any non-nil value

	err := loadLibraryFile(missing)

	require.Nil(t, dcgmLibHandle)

	var loadErr *LibraryLoadError
	require.ErrorAs(t, err, &loadErr)
	require.Equal(t, missing, loadErr.Library)

	// Every common loader names the file it could not open; the fallback text
	// would mean dlerror gave no reason.
	require.Contains(t, loadErr.Reason, missing)
	require.NotEqual(t, "unknown dynamic loader error", loadErr.Reason)
}

// TestLibraryLoadErrorMessage checks the message keeps the "libdcgm.so.4 not
// found" text earlier releases returned, and adds the loader's reason and a
// note that go-dcgm requires DCGM 4.
func TestLibraryLoadErrorMessage(t *testing.T) {
	err := &LibraryLoadError{Library: dcgmLibraryName, Reason: "missing dependency libfoo.so"}

	require.Equal(t,
		"libdcgm.so.4 not found or could not be loaded: missing dependency libfoo.so; go-dcgm requires DCGM 4",
		err.Error(),
	)
}

// TestCloseLibraryClearsHandle checks that closing the library clears its
// handle, so symbol checks after Shutdown report false instead of reading a
// closed handle, and that a second close does nothing.
func TestCloseLibraryClearsHandle(t *testing.T) {
	oldLibHandle := dcgmLibHandle
	t.Cleanup(func() { dcgmLibHandle = oldLibHandle })

	// Loading the library needs DCGM installed but no GPU; CI's unit-test
	// image has it.
	if err := (cgoAdapter{}).loadLibrary(); err != nil {
		t.Skipf("DCGM library not installed: %v", err)
	}
	require.True(t, dcgmSymbolAvailable("dcgmInit"))

	cgoAdapter{}.closeLibrary()

	require.Nil(t, dcgmLibHandle)
	require.False(t, dcgmSymbolAvailable("dcgmInit"))

	// A second close must return without calling dlclose on a nil handle.
	cgoAdapter{}.closeLibrary()

	require.Nil(t, dcgmLibHandle)
}

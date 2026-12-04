//go:build linux && cgo && dcgm_native_fixture

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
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
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	nativeFixtureHandle          = 0x12345678
	nativeFixtureV2Address       = "/tmp/go-dcgm-native-fixture.sock"
	nativeFixtureV2Failure       = "/tmp/go-dcgm-native-fixture-fail.sock"
	nativeFixtureV3Address       = "tcp://fixture.invalid:5555"
	nativeFixtureV3Failure       = "vsock://fixture.invalid/fail"
	nativeFixtureGroupID         = 37
	nativeFixtureGPU             = 9
	nativeFixtureRejectedGPU     = 99
	nativeFixtureRejectedGroup   = "fixture-create-rejected"
	nativeFixtureErrorStatusCode = DCGM_ST_GENERIC_ERROR
)

// TestInitNativeFixturePublishesSessionAndCleanup checks that Init publishes standalone and
// embedded sessions and that cleanup releases each session and library reference.
func TestInitNativeFixturePublishesSessionAndCleanup(t *testing.T) {
	t.Run("standalone", func(t *testing.T) {
		testNativeFixtureSession(t, Standalone, Embedded, "I2", "I2DS", nativeFixtureV2Address, "1")
	})
	t.Run("embedded", func(t *testing.T) {
		testNativeFixtureSession(t, Embedded, Standalone, "IE", "IETS")
	})
}

func testNativeFixtureSession(t *testing.T, sessionMode, previousFixtureMode mode, startCalls, allCalls string, args ...string) {
	t.Helper()
	mux.Lock()
	previousHandle := handle
	previousCounter := dcgmInitCounter
	previousMode := stopMode
	previousLibrary := dcgmLibHandle
	mux.Unlock()
	require.Zero(t, previousCounter)
	require.Nil(t, previousLibrary)

	// Keep a separate loader reference so the test can inspect Init cleanup.
	markerPath := buildNativeFixtureLibraryMarker(t)
	markerLibrary := openNativeFixtureLibrary(markerPath)
	require.NotNil(t, markerLibrary)
	var cleanup func()
	t.Cleanup(func() {
		if cleanup != nil && nativeFixtureInitCounter() > 0 {
			cleanup()
		}
		if dcgmLibHandle != nil && dcgmLibHandle != previousLibrary {
			cgoAdapter{}.closeLibrary()
		}
		if closeStatus := closeNativeFixtureLibrary(markerLibrary); closeStatus != 0 {
			t.Errorf("closing fixture marker returned %d", closeStatus)
		}
		if nativeFixtureLibraryLoaded(markerPath) {
			t.Errorf("fixture marker remains loaded after both handles are closed")
		}
		resetNativeFixture()
		mux.Lock()
		handle = previousHandle
		dcgmInitCounter = previousCounter
		stopMode = previousMode
		dcgmLibHandle = previousLibrary
		mux.Unlock()
	})

	// Confirm that opening by SONAME selects the same marker library.
	markerBySONAME := openNativeFixtureLibrary(dcgmLibraryName)
	require.NotNil(t, markerBySONAME)
	markerPathBySONAME := nativeFixtureLibraryPath(markerBySONAME)
	markerHandleBySONAME := markerLibrary == markerBySONAME
	closeStatus := closeNativeFixtureLibrary(markerBySONAME)
	require.Equal(t, markerPath, markerPathBySONAME)
	require.True(t, markerHandleBySONAME)
	require.Zero(t, closeStatus)
	require.True(t, nativeFixtureLibraryLoaded(markerPath))

	// Start with a different mode to check that Init publishes the new one.
	resetNativeFixture()
	handle = dcgmHandle{}
	dcgmInitCounter = 0
	stopMode = previousFixtureMode

	var err error
	cleanup, err = Init(sessionMode, args...)
	require.NoError(t, err)
	require.NotNil(t, cleanup)
	path, err := GetLoadedLibraryPath()
	require.NoError(t, err)
	require.Equal(t, markerPath, path)
	mux.Lock()
	gotLibrary := dcgmLibHandle
	mux.Unlock()
	require.Equal(t, markerLibrary, gotLibrary)
	require.Equal(t, startCalls, nativeFixtureCallLog())
	require.True(t, nativeFixtureIsInitialized())

	mux.Lock()
	gotCounter, gotMode, gotHandle := dcgmInitCounter, stopMode, handle
	mux.Unlock()
	require.Equal(t, 1, gotCounter)
	require.Equal(t, sessionMode, gotMode)
	require.Equal(t, dcgmHandle{handle: nativeFixtureHandle}, gotHandle)

	cleanup()
	cleanup = nil
	require.Zero(t, nativeFixtureInitCounter())
	require.Nil(t, dcgmLibHandle)
	require.Equal(t, allCalls, nativeFixtureCallLog())
	require.False(t, nativeFixtureIsInitialized(), "the native session must finish shutdown successfully")
	require.True(t, nativeFixtureLibraryLoaded(markerPath), "the test's marker reference must remain after Init cleanup")
	path, err = GetLoadedLibraryPath()
	require.Error(t, err)
	require.Empty(t, path)
}

func TestStartEmbeddedNativeFixtureFailureRollsBackInit(t *testing.T) {
	setupNativeSessionFixture(t)

	setNativeFixtureEmbeddedStartStatus(DCGM_ST_GENERIC_ERROR)

	mux.Lock()
	err := cgoAdapter{}.startEmbedded()
	mux.Unlock()

	requireNativeFixtureError(t, err, DCGM_ST_GENERIC_ERROR, "fixture native operation failed")
	require.ErrorContains(t, err, "error starting nv-hostengine")
	require.Equal(t, "IES", nativeFixtureCallLog())
	require.False(t, nativeFixtureIsInitialized(), "rollback must release native initialization")
	require.Zero(t, handle)
	require.Zero(t, nativeFixtureInitCounter())
}

// TestConnectStandaloneV2NativeFixtureInitFailure checks that an initialization failure leaves
// the session empty.
func TestConnectStandaloneV2NativeFixtureInitFailure(t *testing.T) {
	setupNativeSessionFixture(t)

	setNativeFixtureInitStatus(DCGM_ST_INIT_ERROR)

	err := connectNativeFixtureV2(nativeFixtureV2Address)

	requireNativeFixtureError(t, err, DCGM_ST_INIT_ERROR, "fixture native init failed")
	require.Equal(t, "I", nativeFixtureCallLog())
	require.Zero(t, nativeFixtureInitCounter())
	require.Zero(t, handle)
}

// TestConnectStandaloneV2NativeFixtureFailureRollsBackInit checks that a rejected V2 connection
// shuts down native state.
func TestConnectStandaloneV2NativeFixtureFailureRollsBackInit(t *testing.T) {
	setupNativeSessionFixture(t)

	err := connectNativeFixtureV2(nativeFixtureV2Failure)

	requireNativeFixtureError(t, err, nativeFixtureErrorStatusCode, "fixture native operation failed")
	require.ErrorContains(t, err, "error connecting to nv-hostengine")
	require.Equal(t, "I2S", nativeFixtureCallLog())
	require.Zero(t, nativeFixtureInitCounter())
	require.Zero(t, handle)
}

// TestConnectStandaloneV3NativeFixtureFailureRollsBackInit checks the same cleanup through the V3
// symbol.
func TestConnectStandaloneV3NativeFixtureFailureRollsBackInit(t *testing.T) {
	setupNativeSessionFixture(t)

	require.True(t, dcgmSymbolAvailable("dcgmConnect_v3"))

	err := connectNativeFixtureV3(nativeFixtureV3Failure)

	requireNativeFixtureError(t, err, nativeFixtureErrorStatusCode, "fixture native operation failed")
	require.ErrorContains(t, err, "error connecting to nv-hostengine")
	require.Equal(t, "I3S", nativeFixtureCallLog())
	require.Zero(t, nativeFixtureInitCounter())
	require.Zero(t, handle)
}

// TestConnectStandaloneV3NativeFixtureSuccessAndShutdown checks the V3 connection and its
// shutdown call order.
func TestConnectStandaloneV3NativeFixtureSuccessAndShutdown(t *testing.T) {
	setupNativeSessionFixture(t)

	require.True(t, dcgmSymbolAvailable("dcgmConnect_v3"))
	require.NoError(t, connectNativeFixtureV3(nativeFixtureV3Address))
	require.Equal(t, dcgmHandle{handle: nativeFixtureHandle}, handle)
	require.Equal(t, "I3", nativeFixtureCallLog())

	markNativeFixtureSessionActive()
	require.NoError(t, Shutdown())
	require.Zero(t, nativeFixtureInitCounter())
	require.Nil(t, dcgmLibHandle)
	require.Equal(t, "I3DS", nativeFixtureCallLog())
}

// TestCreateGroupWithContextNativeFixture exercises group changes and verifies the statuses
// returned by DCGM.
func TestCreateGroupWithContextNativeFixture(t *testing.T) {
	setupNativeSessionFixture(t)

	require.NoError(t, connectNativeFixtureV2(nativeFixtureV2Address))
	markNativeFixtureSessionActive()

	_, err := CreateGroupWithContext(context.Background(), nativeFixtureRejectedGroup)
	requireNativeFixtureError(t, err, DCGM_ST_NOT_CONFIGURED, "fixture group not found")

	group, err := CreateGroupWithContext(context.Background(), "fixture mixed group")
	require.NoError(t, err)
	require.Equal(t, GroupHandle{handle: nativeFixtureGroupID}, group)

	err = AddToGroup(group, nativeFixtureRejectedGPU)
	requireNativeFixtureError(t, err, nativeFixtureErrorStatusCode, "fixture native operation failed")
	require.NoError(t, AddToGroup(group, nativeFixtureGPU))
	requireNativeGroupInfo(t, group)
	requireNativeGroupInfoError(t, GroupHandle{handle: 51}, DCGM_ST_NOT_CONFIGURED, "fixture group not found")
	require.NoError(t, RemoveFromGroup(group, nativeFixtureGPU))
	require.NoError(t, DestroyGroup(group))
	require.NoError(t, Shutdown())

	require.Equal(t, "I2CCAAGGRXDS", nativeFixtureCallLog())
	require.Zero(t, nativeFixtureInitCounter())
	require.Nil(t, dcgmLibHandle)
}

func TestNativeStartEmbeddedV2RequestAndRollback(t *testing.T) {
	options := EmbeddedOptions{
		LogFile:  "/tmp/native-session.log",
		Severity: LoggingWarning,
		Denylist: []ModuleID{ModuleHealth, ModuleDiag},
	}
	for _, failStart := range []bool{false, true} {
		name := "success"
		if failStart {
			name = "start failure rolls back init"
		}
		t.Run(name, func(t *testing.T) {
			setupNativeSessionFixture(t)
			if failStart {
				setNativeFixtureEmbeddedOptionsStatus(DCGM_ST_GENERIC_ERROR)
			}

			err := startEmbeddedOptionsWithCalls(cgoAdapter{}, options)
			if failStart {
				requireNativeFixtureError(t, err, DCGM_ST_GENERIC_ERROR, "fixture native operation failed")
				require.Zero(t, handle)
				require.False(t, nativeFixtureIsInitialized())
			} else {
				require.NoError(t, err)
				require.Equal(t, uintptr(0x76543210), uintptr(handle.handle))
				require.True(t, nativeFixtureIsInitialized())
				requireNativeFixtureError(t, (cgoAdapter{}).shutdownDCGM(), DCGM_ST_BADPARAM, "fixture request mismatch")
				require.NoError(t, (cgoAdapter{}).stopEmbedded())
				require.False(t, nativeFixtureIsInitialized())
			}
			wantCalls := "IVS"
			if !failStart {
				wantCalls = "IVSTS"
			}
			require.Equal(t, wantCalls, nativeFixtureCallLog())
		})
	}
}

// setupNativeSessionFixture opens the linked test library and clears the fixture session state
// for the case.
func setupNativeSessionFixture(t *testing.T) {
	t.Helper()
	setupLinkedNativeFixture(t, dcgmHandle{}, 0)
	resetNativeFixture()
	t.Cleanup(resetNativeFixture)
}

// buildNativeFixtureLibraryMarker builds an identifiable library that Init can open by its SONAME.
func buildNativeFixtureLibraryMarker(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "marker.c")
	library := filepath.Join(dir, dcgmLibraryName)
	require.NoError(t, os.WriteFile(source, []byte("void dcgmNativeFixtureMarker(void) {}\n"), 0o600))
	cmd := exec.Command("cc", "-shared", "-fPIC", "-Wl,-soname,"+dcgmLibraryName, source, "-o", library)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", output)
	return library
}

// connectNativeFixtureV2 runs the V2 connection adapter while holding the session lock.
func connectNativeFixtureV2(address string) error {
	mux.Lock()
	defer mux.Unlock()
	return cgoAdapter{}.connectStandalone(address, "1")
}

// connectNativeFixtureV3 runs the V3 connection adapter while holding the session lock.
func connectNativeFixtureV3(address string) error {
	mux.Lock()
	defer mux.Unlock()
	return cgoAdapter{}.connectStandalone(address)
}

// markNativeFixtureSessionActive publishes the connected fixture so the test can call Shutdown.
func markNativeFixtureSessionActive() {
	mux.Lock()
	dcgmInitCounter = 1
	stopMode = Standalone
	mux.Unlock()
}

// nativeFixtureInitCounter reads the package initialization count under the session lock.
func nativeFixtureInitCounter() int {
	mux.Lock()
	defer mux.Unlock()
	return dcgmInitCounter
}

// requireNativeFixtureError checks that a failure retains the native status and message.
func requireNativeFixtureError(t *testing.T, err error, code int, message string) {
	t.Helper()
	require.Error(t, err)
	var native *Error
	require.True(t, errors.As(err, &native), "error %v must preserve its native status", err)
	require.Equal(t, code, int(native.Code))
	require.Equal(t, message, native.Error())
}

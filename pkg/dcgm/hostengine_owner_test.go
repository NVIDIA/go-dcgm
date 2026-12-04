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
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const hostengineOwnerChildEnv = "GO_DCGM_HOSTENGINE_OWNER_CHILD"

func TestHostengineOwnerCleanupReapsChildAndRemovesSocket(t *testing.T) {
	owner := startHostengineOwnerFixture(t, "wait")
	dir := owner.socketDir

	require.NoError(t, owner.cleanup())
	require.True(t, owner.waitForExit(0))
	require.NoDirExists(t, dir)
}

func TestHostengineOwnerStartsChildInSeparateProcessGroup(t *testing.T) {
	owner := startHostengineOwnerFixture(t, "wait")
	childGroup, err := syscall.Getpgid(owner.process.Pid)
	require.NoError(t, err)
	parentGroup, err := syscall.Getpgid(os.Getpid())
	require.NoError(t, err)
	require.Equal(t, owner.process.Pid, childGroup)
	require.NotEqual(t, parentGroup, childGroup)
	require.NoError(t, owner.cleanup())
}

func TestHostengineOwnerCleanupKillsChildThatIgnoresTerm(t *testing.T) {
	owner := startHostengineOwnerFixture(t, "ignore-term")
	dir := owner.socketDir

	require.NoError(t, owner.stopProcess(20*time.Millisecond, time.Second))
	var exitErr *exec.ExitError
	require.ErrorAs(t, owner.waitErr, &exitErr)
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	require.True(t, ok)
	require.True(t, status.Signaled())
	require.Equal(t, syscall.SIGKILL, status.Signal())
	require.NoError(t, owner.cleanup())
	require.True(t, owner.waitForExit(0))
	require.NoDirExists(t, dir)
}

func TestStartHostengineWithCallsRollsBackAfterInitializationFailure(t *testing.T) {
	initializationErr := errors.New("initialization failed")
	owner := startHostengineOwnerFixtureWithoutStart(t)
	dir := owner.socketDir
	previousOwner := activeHostengine
	activeHostengine = owner
	t.Cleanup(func() { activeHostengine = previousOwner })

	err := startHostengineWithCalls(
		func() error { return owner.startCommand(hostengineOwnerChildCommand(t, "wait")) },
		func() error { return initializationErr },
		func() error {
			t.Fatal("connect ran after initialization failed")
			return nil
		},
		cleanupHostengineOwner,
	)

	require.ErrorIs(t, err, initializationErr)
	require.Nil(t, activeHostengine)
	require.True(t, owner.waitForExit(0))
	require.NoDirExists(t, dir)
}

func TestHostengineOwnerCleanupPreservesUnexpectedExit(t *testing.T) {
	owner := startHostengineOwnerFixture(t, "exit-seven")
	require.True(t, owner.waitForExit(time.Second))
	dir := owner.socketDir

	err := owner.cleanup()
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	require.True(t, ok)
	require.Equal(t, 7, status.ExitStatus())
	require.NoDirExists(t, dir)
}

func TestHostengineOwnerUsesAbsoluteSocketPathWithRelativeTMPDIR(t *testing.T) {
	workingDir, err := os.Getwd()
	require.NoError(t, err)
	firstDir := shortTempDir(t)
	secondDir := shortTempDir(t)
	t.Cleanup(func() { require.NoError(t, os.Chdir(workingDir)) })
	require.NoError(t, os.Chdir(firstDir))
	require.NoError(t, os.Mkdir("relative-tmp", 0o700))
	t.Setenv("TMPDIR", "relative-tmp")

	owner, err := newHostengineOwner()
	require.NoError(t, err)
	dir := owner.socketDir
	require.True(t, filepath.IsAbs(owner.socketPath))
	require.Less(t, len(owner.socketPath), maxUnixSocketPathBytes)

	require.NoError(t, os.Chdir(secondDir))
	require.NoError(t, owner.cleanup())
	require.NoDirExists(t, dir)
}

func TestFreshInitPathsCleanPreviousHostengineOwnerAfterValidation(t *testing.T) {
	require.Zero(t, initCounterForTest())
	previousOwner := activeHostengine
	t.Cleanup(func() {
		if activeHostengine != previousOwner {
			if err := cleanupHostengineOwner(); err != nil {
				t.Errorf("clean up previous hostengine owner: %v", err)
			}
		}
		activeHostengine = previousOwner
	})

	owner := startHostengineOwnerFixture(t, "wait")
	ownerDir := owner.socketDir
	activeHostengine = owner

	_, err := Init(mode(99))
	require.ErrorIs(t, err, ErrInvalidMode)
	require.Same(t, owner, activeHostengine)
	require.DirExists(t, owner.socketDir)
	require.False(t, owner.waitForExit(0))

	_, err = InitEmbedded(EmbeddedOptions{LogFile: "invalid\x00path"})
	require.Error(t, err)
	require.Same(t, owner, activeHostengine)
	require.DirExists(t, owner.socketDir)
	require.False(t, owner.waitForExit(0))

	loadErr := errors.New("library load failed")
	session := NewMockSessionCalls(gomock.NewController(t))
	session.EXPECT().loadLibrary().Return(loadErr)
	require.ErrorIs(t, initDCGMWithCalls(session, Embedded), loadErr)
	require.Nil(t, activeHostengine)
	require.NoDirExists(t, ownerDir)
	require.True(t, owner.waitForExit(0))

	embeddedOwner := startHostengineOwnerFixture(t, "wait")
	embeddedOwnerDir := embeddedOwner.socketDir
	activeHostengine = embeddedOwner
	embedded := NewMockEmbeddedSessionCalls(gomock.NewController(t))
	embedded.EXPECT().loadLibrary().Return(loadErr)
	require.ErrorIs(t, initEmbeddedWithCalls(embedded, EmbeddedOptions{}), loadErr)
	require.Nil(t, activeHostengine)
	require.NoDirExists(t, embeddedOwnerDir)
	require.True(t, embeddedOwner.waitForExit(0))
}

func TestHostengineOwnerChild(t *testing.T) {
	switch os.Getenv(hostengineOwnerChildEnv) {
	case "wait":
		writeHostengineOwnerChildReady(t)
		time.Sleep(30 * time.Second)
	case "ignore-term":
		signal.Ignore(syscall.SIGTERM)
		writeHostengineOwnerChildReady(t)
		time.Sleep(30 * time.Second)
	case "exit-seven":
		writeHostengineOwnerChildReady(t)
		os.Exit(7)
	}
}

func startHostengineOwnerFixture(t *testing.T, mode string) *hostengineOwner {
	t.Helper()
	owner := startHostengineOwnerFixtureWithoutStart(t)
	cmd := hostengineOwnerChildCommand(t, mode)
	stdout, childStdout, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = stdout.Close()
		_ = childStdout.Close()
	})
	cmd.Stdout = childStdout
	if startErr := owner.startCommand(cmd); startErr != nil {
		_ = stdout.Close()
		_ = childStdout.Close()
		require.NoError(t, startErr)
	}
	require.NoError(t, childStdout.Close())
	ready := make([]byte, len("ready"))
	_, err = io.ReadFull(stdout, ready)
	closeErr := stdout.Close()
	require.NoError(t, err)
	require.NoError(t, closeErr)
	require.Equal(t, "ready", string(ready))
	return owner
}

func startHostengineOwnerFixtureWithoutStart(t *testing.T) *hostengineOwner {
	t.Helper()
	t.Setenv("TMPDIR", shortTempDir(t))
	owner, err := newHostengineOwner()
	require.NoError(t, err)
	t.Cleanup(func() {
		if owner.complete() {
			return
		}
		if err := owner.cleanup(); err != nil {
			t.Errorf("clean up hostengine owner fixture: %v", err)
		}
	})
	return owner
}

func hostengineOwnerChildCommand(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	// The child test binary takes only this fixed test filter and fixture mode.
	//nolint:gosec // Starts the current test binary with a fixed test filter.
	cmd := exec.Command(os.Args[0], "-test.run=^TestHostengineOwnerChild$")
	cmd.Env = append(os.Environ(), hostengineOwnerChildEnv+"="+mode)
	cmd.Stderr = io.Discard
	return cmd
}

func writeHostengineOwnerChildReady(t *testing.T) {
	if _, err := os.Stdout.WriteString("ready"); err != nil {
		t.Fatalf("write child readiness: %v", err)
	}
}

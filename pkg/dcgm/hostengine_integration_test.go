//go:build linux && cgo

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
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestStartHostengineOwnsOnlyItsChild(t *testing.T) {
	require.Zero(t, dcgmInitCounter, "the hostengine ownership test needs a fresh session")
	t.Setenv("TMPDIR", shortHostengineTempDir(t))
	binary, err := exec.LookPath("nv-hostengine")
	require.NoError(t, err)

	independent, err := newHostengineOwner()
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := independent.cleanup(); err != nil {
			t.Errorf("clean up independent nv-hostengine: %v", err)
		}
	})
	require.NoError(t, independent.start(binary))
	requireHostengineSocketReady(t, independent.socketPath)
	if !t.Run("independent hostengine serves before", func(t *testing.T) {
		probeStandaloneHostengine(t, independent.socketPath)
	}) {
		return
	}

	if !t.Run("StartHostengine stops only its child", func(t *testing.T) {
		probeStartHostengine(t)
	}) {
		return
	}

	require.False(t, independent.waitForExit(0), "independent hostengine process exited")
	require.DirExists(t, independent.socketDir)
	require.FileExists(t, independent.socketPath)
	if !t.Run("independent hostengine serves after", func(t *testing.T) {
		probeStandaloneHostengine(t, independent.socketPath)
	}) {
		return
	}
	require.False(t, independent.waitForExit(0), "independent hostengine process exited after query")
}

func probeStartHostengine(t *testing.T) {
	t.Helper()
	cleanup, err := Init(StartHostengine)
	require.NoError(t, err)
	released := false
	t.Cleanup(func() {
		if !released {
			if shutdownErr := Shutdown(); shutdownErr != nil {
				t.Errorf("shut down StartHostengine probe: %v", shutdownErr)
			}
		}
		cleanup()
	})
	owner := activeHostengine
	require.NotNil(t, owner)
	dir, socketPath := owner.socketDir, owner.socketPath

	count, err := GetAllDeviceCount()
	require.NoError(t, err)
	require.Positive(t, count)

	err = Shutdown()
	released = true
	require.NoError(t, err)
	require.True(t, owner.waitForExit(0), "owned nv-hostengine was not reaped")
	require.NoDirExists(t, dir)
	require.NoFileExists(t, socketPath)
	require.Nil(t, activeHostengine)
}

func probeStandaloneHostengine(t *testing.T, socketPath string) {
	t.Helper()
	require.NotEmpty(t, socketPath)
	cleanup, err := Init(Standalone, socketPath, "1")
	require.NoError(t, err)
	released := false
	t.Cleanup(func() {
		if !released {
			if shutdownErr := Shutdown(); shutdownErr != nil {
				t.Errorf("shut down standalone hostengine probe: %v", shutdownErr)
			}
		}
		cleanup()
	})

	count, err := GetAllDeviceCount()
	require.NoError(t, err)
	require.Positive(t, count)

	err = Shutdown()
	released = true
	require.NoError(t, err)
}

func requireHostengineSocketReady(t *testing.T, socketPath string) {
	t.Helper()
	require.Eventually(t, func() bool {
		conn, err := net.DialTimeout("unix", socketPath, 100*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}, 15*time.Second, 100*time.Millisecond)
}

func shortHostengineTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "go-dcgm-")
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove hostengine temporary directory: %v", err)
		}
	})
	return dir
}

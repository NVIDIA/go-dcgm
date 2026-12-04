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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const (
	maxUnixSocketPathBytes    = 108
	hostengineSocketName      = "hostengine.sock"
	hostengineStopGracePeriod = 2 * time.Second
	hostengineKillWaitPeriod  = 2 * time.Second
)

var activeHostengine *hostengineOwner

type hostengineOwner struct {
	process         *os.Process
	done            chan struct{}
	waitErr         error
	expectedSignals []syscall.Signal
	socketDir       string
	socketPath      string
}

func newHostengineOwner() (*hostengineOwner, error) {
	tmpDir, err := filepath.Abs(os.TempDir())
	if err != nil {
		return nil, fmt.Errorf("error resolving temporary directory: %w", err)
	}

	dir, err := os.MkdirTemp(tmpDir, "dcgm-hostengine-")
	if err != nil {
		return nil, fmt.Errorf("error creating socket directory: %w", err)
	}

	socketPath := filepath.Join(dir, hostengineSocketName)
	owner := &hostengineOwner{socketDir: dir, socketPath: socketPath}
	if err := checkSocketPathLength(socketPath); err != nil {
		return nil, errors.Join(err, owner.cleanup())
	}

	return owner, nil
}

func checkSocketPathLength(socketPath string) error {
	if len(socketPath) >= maxUnixSocketPathBytes {
		return fmt.Errorf(
			"nv-hostengine socket path %q is %d bytes, longer than the %d-byte limit; set TMPDIR to a shorter directory",
			socketPath, len(socketPath), maxUnixSocketPathBytes-1,
		)
	}
	return nil
}

func (owner *hostengineOwner) start(binary string) error {
	//nolint:gosec // The executable comes from exec.LookPath and the options are fixed.
	cmd := exec.Command(binary, "--no-daemon", "--domain-socket", owner.socketPath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return owner.startCommand(cmd)
}

func (owner *hostengineOwner) startCommand(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("error starting nv-hostengine: %w", err)
	}

	owner.process = cmd.Process
	owner.done = make(chan struct{})
	go func() {
		owner.waitErr = cmd.Wait()
		close(owner.done)
	}()
	return nil
}

func (owner *hostengineOwner) cleanup() error {
	var failures []error
	if err := owner.stopProcess(hostengineStopGracePeriod, hostengineKillWaitPeriod); err != nil {
		failures = append(failures, err)
	}
	if owner.process != nil && !owner.waitForExit(0) {
		return errors.Join(failures...)
	}

	if owner.socketDir != "" {
		if err := os.RemoveAll(owner.socketDir); err != nil {
			failures = append(failures, fmt.Errorf("error removing nv-hostengine directory: %w", err))
		} else {
			owner.socketDir = ""
			owner.socketPath = ""
		}
	}
	return errors.Join(failures...)
}

func (owner *hostengineOwner) stopProcess(gracefulWait, killWait time.Duration) error {
	if owner.process == nil || owner.waitForExit(0) {
		return owner.waitErrorForStop()
	}

	var failures []error
	if err := owner.signal(syscall.SIGTERM); err != nil && !isFinishedProcessError(err) {
		failures = append(failures, fmt.Errorf("error signaling owned nv-hostengine process %d: %w", owner.process.Pid, err))
	}
	if owner.waitForExit(gracefulWait) {
		return errors.Join(append(failures, owner.waitErrorForStop())...)
	}

	if err := owner.process.Kill(); err != nil && !isFinishedProcessError(err) {
		failures = append(failures, fmt.Errorf("error killing owned nv-hostengine process %d: %w", owner.process.Pid, err))
	} else if err == nil {
		owner.expectedSignals = append(owner.expectedSignals, syscall.SIGKILL)
	}
	if owner.waitForExit(killWait) {
		return errors.Join(append(failures, owner.waitErrorForStop())...)
	}

	failures = append(failures, fmt.Errorf(
		"timed out after %s waiting for owned nv-hostengine process %d to exit",
		killWait, owner.process.Pid,
	))
	return errors.Join(failures...)
}

func (owner *hostengineOwner) signal(signal syscall.Signal) error {
	if err := owner.process.Signal(signal); err != nil {
		return err
	}
	owner.expectedSignals = append(owner.expectedSignals, signal)
	return nil
}

func (owner *hostengineOwner) waitForExit(timeout time.Duration) bool {
	if owner.done == nil {
		return true
	}
	select {
	case <-owner.done:
		return true
	default:
	}
	if timeout <= 0 {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-owner.done:
		return true
	case <-timer.C:
		return false
	}
}

func (owner *hostengineOwner) waitErrorForStop() error {
	if owner.done == nil || !owner.waitForExit(0) {
		return nil
	}

	err := owner.waitErr
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			for _, signal := range owner.expectedSignals {
				if status.Signal() == signal {
					return nil
				}
			}
		}
	}
	return err
}

func (owner *hostengineOwner) complete() bool {
	return owner.socketDir == "" && (owner.done == nil || owner.waitForExit(0))
}

func cleanupHostengineOwner() error {
	if activeHostengine == nil {
		return nil
	}

	owner := activeHostengine
	err := owner.cleanup()
	if owner.complete() {
		activeHostengine = nil
	}
	return err
}

func startHostengineWithCalls(startChild, initializeDCGM, connect, cleanup func() error) (err error) {
	defer func() {
		if err != nil {
			if cleanupErr := cleanup(); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("error cleaning up nv-hostengine after startup failure: %w", cleanupErr))
			}
		}
	}()

	if err := startChild(); err != nil {
		return err
	}
	if err := initializeDCGM(); err != nil {
		return err
	}
	if err := connect(); err != nil {
		return err
	}
	return nil
}

func isFinishedProcessError(err error) bool {
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH)
}

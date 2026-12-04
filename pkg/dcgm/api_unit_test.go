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
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func setInitCounterForTest(t *testing.T, value int) {
	t.Helper()

	mux.Lock()
	previous := dcgmInitCounter
	previousGeneration := dcgmSessionGeneration
	dcgmInitCounter = value
	mux.Unlock()

	t.Cleanup(func() {
		mux.Lock()
		dcgmInitCounter = previous
		dcgmSessionGeneration = previousGeneration
		mux.Unlock()
	})
	require.Equal(t, 0, previous, "test requires clean DCGM init counter")
}

func TestInitWithNegativeCounterReturnsErrorWithoutCleanup(t *testing.T) {
	setInitCounterForTest(t, -2)

	cleanup, err := Init(Embedded)

	require.Error(t, err)
	require.Nil(t, cleanup)
	require.Contains(t, err.Error(), "shutdown() is called 2 times, before init()")
	require.Equal(t, -2, initCounterForTest())
}

func TestShutdownBeforeInitDoesNotCorruptCounter(t *testing.T) {
	setInitCounterForTest(t, 0)

	err := Shutdown()

	require.Error(t, err)
	require.Contains(t, err.Error(), "init() needs to be called before shutdown()")
	require.Equal(t, 0, initCounterForTest())

	err = Shutdown()

	require.Error(t, err)
	require.Contains(t, err.Error(), "init() needs to be called before shutdown()")
	require.Equal(t, 0, initCounterForTest())
}

func TestConcurrentShutdownBeforeInitDoesNotCorruptCounter(t *testing.T) {
	setInitCounterForTest(t, 0)

	const workers = 16
	start := make(chan struct{})
	errs := make(chan error, workers)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- Shutdown()
		}()
	}

	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.Error(t, err)
		require.Contains(t, err.Error(), "init() needs to be called before shutdown()")
	}
	require.Equal(t, 0, initCounterForTest())
}

// TestSessionCleanupReleasesItsReferenceOnceConcurrently checks that concurrent
// calls to one cleanup release only its reference.
func TestSessionCleanupReleasesItsReferenceOnceConcurrently(t *testing.T) {
	setInitCounterForTest(t, 2)

	mux.Lock()
	generation := dcgmSessionGeneration
	mux.Unlock()
	shutdownCalls := 0
	shutdownFunc := func() error {
		shutdownCalls++
		return nil
	}
	cleanupA := sessionCleanup(generation, shutdownFunc, "")
	cleanupB := sessionCleanup(generation, shutdownFunc, "")

	const callers = 16
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			cleanupA()
		}()
	}
	close(start)
	wg.Wait()

	require.Equal(t, 1, initCounterForTest(), "duplicate cleanup calls release only one reference")
	require.Zero(t, shutdownCalls, "reference B keeps the native session active")

	cleanupB()
	cleanupB()
	require.Zero(t, initCounterForTest())
	require.Equal(t, 1, shutdownCalls, "last reference shuts down the session once")
}

// TestSessionCleanupIgnoresStaleGeneration checks that an old cleanup cannot
// shut down a newer session.
func TestSessionCleanupIgnoresStaleGeneration(t *testing.T) {
	setInitCounterForTest(t, 1)

	mux.Lock()
	staleGeneration := dcgmSessionGeneration
	dcgmSessionGeneration++
	activeGeneration := dcgmSessionGeneration
	mux.Unlock()

	staleShutdowns := 0
	staleCleanup := sessionCleanup(staleGeneration, func() error {
		staleShutdowns++
		return nil
	}, "")
	activeShutdowns := 0
	activeCleanup := sessionCleanup(activeGeneration, func() error {
		activeShutdowns++
		return nil
	}, "")

	staleCleanup()
	staleCleanup()
	require.Equal(t, 1, initCounterForTest(), "stale cleanup leaves the replacement session active")
	require.Zero(t, staleShutdowns)

	activeCleanup()
	require.Zero(t, initCounterForTest())
	require.Equal(t, 1, activeShutdowns)
}

// TestSessionCleanupIgnoresInactiveSession checks that cleanup after shutdown
// is silent and does not call native shutdown again.
func TestSessionCleanupIgnoresInactiveSession(t *testing.T) {
	setInitCounterForTest(t, 0)

	mux.Lock()
	generation := dcgmSessionGeneration
	mux.Unlock()
	shutdownCalls := 0
	cleanup := sessionCleanup(generation, func() error {
		shutdownCalls++
		return nil
	}, "Failed to shutdown DCGM: %v\n")

	stderr := captureStderr(t, func() {
		cleanup()
		cleanup()
	})
	require.Empty(t, stderr, "inactive cleanup calls do not report an error")
	require.Zero(t, initCounterForTest())
	require.Zero(t, shutdownCalls)
}

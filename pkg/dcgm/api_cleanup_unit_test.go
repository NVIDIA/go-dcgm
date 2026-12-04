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
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// TestSessionCleanupReportsNativeShutdownFailure checks that a failed native
// shutdown is reported and still consumes the final reference.
func TestSessionCleanupReportsNativeShutdownFailure(t *testing.T) {
	setInitCounterForTest(t, 1)

	mux.Lock()
	generation := dcgmSessionGeneration
	previousMode := stopMode
	stopMode = Embedded
	mux.Unlock()
	t.Cleanup(func() {
		mux.Lock()
		stopMode = previousMode
		mux.Unlock()
	})

	native := NewMockSessionCalls(gomock.NewController(t))
	failure := &Error{msg: "native shutdown failed", Code: DCGM_ST_GENERIC_ERROR}
	gomock.InOrder(
		native.EXPECT().stopEmbedded().Return(failure),
		native.EXPECT().closeLibrary(),
	)
	cleanup := sessionCleanup(generation, func() error {
		return shutdownWithCalls(native)
	}, "Failed to shutdown DCGM with error: `%v`")

	stderr := captureStderr(t, cleanup)
	require.Contains(t, stderr, "Failed to shutdown DCGM with error: `native shutdown failed`")
	require.Zero(t, initCounterForTest(), "a failed final native teardown still consumes its reference")

	cleanup()
	require.Zero(t, initCounterForTest())
}

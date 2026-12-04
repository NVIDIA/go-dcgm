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
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// initCounterForTest returns the DCGM reference count under the lifecycle lock.
func initCounterForTest() int {
	mux.Lock()
	defer mux.Unlock()

	return dcgmInitCounter
}

// captureStderr redirects standard error while call runs so tests can inspect it.
func captureStderr(t *testing.T, call func()) string {
	t.Helper()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	previous := os.Stderr
	os.Stderr = writer
	defer func() {
		os.Stderr = previous
		_ = reader.Close()
		_ = writer.Close()
	}()

	call()
	require.NoError(t, writer.Close())
	output, err := io.ReadAll(reader)
	require.NoError(t, err)

	return string(output)
}

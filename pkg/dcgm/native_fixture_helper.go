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

/*
#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include <dlfcn.h>
#include <link.h>
#include <stdlib.h>

#include "testdata/session_group_native_fixture.h"

// dcgmNativeFixtureOpenSelf returns a loader handle for the test binary.
static void *dcgmNativeFixtureOpenSelf(void) {
	return dlopen(NULL, RTLD_NOW | RTLD_GLOBAL);
}

// dcgmNativeFixtureOpenLibrary opens the specified library for symbol lookup.
static void *dcgmNativeFixtureOpenLibrary(const char *path) {
	return dlopen(path, RTLD_NOW | RTLD_GLOBAL);
}

// dcgmNativeFixtureCloseLibrary releases the caller's loader reference.
static int dcgmNativeFixtureCloseLibrary(void *library) {
	return dlclose(library);
}

// dcgmNativeFixtureLibraryPath obtains the loaded object's path from the loader.
static const char *dcgmNativeFixtureLibraryPath(void *library) {
	struct link_map *object = NULL;
	if (library != NULL && dlinfo(library, RTLD_DI_LINKMAP, &object) == 0 && object != NULL) {
		return object->l_name;
	}
	return NULL;
}

// dcgmNativeFixtureLibraryLoaded probes for an existing library reference without leaving one open.
static int dcgmNativeFixtureLibraryLoaded(const char *path) {
	void *library = dlopen(path, RTLD_NOW | RTLD_NOLOAD);
	if (library == NULL) {
		return 0;
	}
	dlclose(library);
	return 1;
}
*/
import "C"

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"
)

// setupLinkedNativeFixture exposes the test binary's native symbols through
// the loader. Tests using it must run serially because DCGM state is global.
func setupLinkedNativeFixture(t *testing.T, fixtureHandle dcgmHandle, initCount int) {
	t.Helper()

	mux.Lock()
	previousLibrary, previousHandle, previousCount, previousMode := dcgmLibHandle, handle, dcgmInitCounter, stopMode
	mux.Unlock()
	require.Nil(t, previousLibrary, "native fixture tests need an unloaded library")
	require.Zero(t, previousCount, "native fixture tests need no active DCGM session")

	library := openNativeFixtureSelf()
	require.NotNil(t, library, "open the test binary for native fixture symbol lookup")
	mux.Lock()
	dcgmLibHandle, handle, dcgmInitCounter, stopMode = library, fixtureHandle, initCount, Standalone
	mux.Unlock()

	t.Cleanup(func() {
		mux.Lock()
		currentLibrary := dcgmLibHandle
		dcgmLibHandle, handle, dcgmInitCounter, stopMode = previousLibrary, previousHandle, previousCount, previousMode
		mux.Unlock()

		// A session test can release the fixture library through Shutdown.
		if currentLibrary == library {
			require.Zero(t, closeNativeFixtureLibrary(library))
		} else {
			require.Nil(t, currentLibrary, "test must restore any temporary replacement library")
		}
	})
}

// openNativeFixtureSelf opens the test binary for lookup of its linked fixture symbols.
func openNativeFixtureSelf() unsafe.Pointer {
	return C.dcgmNativeFixtureOpenSelf()
}

// openNativeFixtureLibrary opens the library at path for symbol lookup during a test.
func openNativeFixtureLibrary(path string) unsafe.Pointer {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	return C.dcgmNativeFixtureOpenLibrary(cPath)
}

// closeNativeFixtureLibrary releases one reference acquired by a fixture test.
func closeNativeFixtureLibrary(library unsafe.Pointer) int {
	return int(C.dcgmNativeFixtureCloseLibrary(library))
}

// nativeFixtureLibraryPath returns the path recorded by the dynamic loader.
func nativeFixtureLibraryPath(library unsafe.Pointer) string {
	path := C.dcgmNativeFixtureLibraryPath(library)
	if path == nil {
		return ""
	}
	return C.GoString(path)
}

// nativeFixtureLibraryLoaded reports whether the loader still holds the library at path.
func nativeFixtureLibraryLoaded(path string) bool {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	return C.dcgmNativeFixtureLibraryLoaded(cPath) != 0
}

// resetNativeFixture clears session state, injected failures, and recorded calls.
func resetNativeFixture() {
	C.dcgmNativeFixtureReset()
}

// setNativeFixtureInitStatus sets the result of the next native initialization calls.
func setNativeFixtureInitStatus(status int) {
	C.dcgmNativeFixtureSetInitStatus(C.int(status))
}

func setNativeFixtureEmbeddedStartStatus(status int) {
	C.dcgmNativeFixtureSetEmbeddedStartStatus(C.int(status))
}

func setNativeFixtureEmbeddedOptionsStatus(status int) {
	C.dcgmNativeFixtureSetEmbeddedOptionsStatus(C.int(status))
}

func nativeFixtureIsInitialized() bool {
	return C.dcgmNativeFixtureIsInitialized() != 0
}

// nativeFixtureCallLog returns the recorded native calls in order.
func nativeFixtureCallLog() string {
	return C.GoString(C.dcgmNativeFixtureCallLog())
}

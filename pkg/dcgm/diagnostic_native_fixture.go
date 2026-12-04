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
#include "testdata/diagnostic_native_fixture.h"
*/
import "C"

func resetDiagnosticFixture() {
	C.dcgmDiagnosticFixtureReset()
}

func setDiagnosticFixtureHostVersion(minor, patch uint) {
	C.dcgmDiagnosticFixtureSetHostVersion(C.uint(minor), C.uint(patch))
}

func setDiagnosticFixtureMultiNodeResult(status int) {
	C.dcgmDiagnosticFixtureSetMultiNodeResult(C.int(status))
}

func setDiagnosticFixtureActionResult(status int) {
	C.dcgmDiagnosticFixtureSetActionResult(C.int(status))
}

func setDiagnosticFixtureLevelResult(status int) {
	C.dcgmDiagnosticFixtureSetLevelResult(C.int(status))
}

func setDiagnosticFixturePauseResult(status int) {
	C.dcgmDiagnosticFixtureSetPauseResult(C.int(status))
}

func setDiagnosticFixtureMultiNodeBlocked(blocked bool) {
	value := C.int(0)
	if blocked {
		value = 1
	}
	C.dcgmDiagnosticFixtureSetMultiNodeBlocked(value)
}

func setDiagnosticFixtureMultiNodeHoldAfterStop(hold bool) {
	value := C.int(0)
	if hold {
		value = 1
	}
	C.dcgmDiagnosticFixtureSetMultiNodeHoldAfterStop(value)
}

func diagnosticFixtureMultiNodeStarted() bool {
	return C.dcgmDiagnosticFixtureMultiNodeStarted() != 0
}

func diagnosticFixtureMultiNodeStopObserved() bool {
	return C.dcgmDiagnosticFixtureMultiNodeStopObserved() != 0
}

func diagnosticFixtureMultiNodeFinished() bool {
	return C.dcgmDiagnosticFixtureMultiNodeFinished() != 0
}

func diagnosticFixtureCallLog() string {
	return C.GoString(C.dcgmDiagnosticFixtureCallLog())
}

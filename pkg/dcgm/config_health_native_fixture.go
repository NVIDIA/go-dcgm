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
#include "testdata/config_health_native_fixture.h"
*/
import "C"

func resetConfigHealthFixture() {
	C.dcgmConfigHealthFixtureReset()
}

func setConfigHealthFixtureClientMinor(minor uint) {
	C.dcgmConfigHealthFixtureSetClientMinor(C.uint(minor))
}

func setConfigHealthFixtureConfigType(kind ConfigType) {
	C.dcgmConfigHealthFixtureSetConfigType(C.int(kind))
}

func setConfigHealthFixtureConfigGetResult(status int, statusCount uint) {
	C.dcgmConfigHealthFixtureSetConfigGetResult(C.int(status), C.uint(statusCount))
}

func setConfigHealthFixtureHealthSetResult(status int) {
	C.dcgmConfigHealthFixtureSetHealthSetResult(C.int(status))
}

func configHealthFixtureCallLog() string {
	return C.GoString(C.dcgmConfigHealthFixtureCallLog())
}

func configHealthFixtureStatusLive() bool {
	return C.dcgmConfigHealthFixtureStatusLive() != 0
}

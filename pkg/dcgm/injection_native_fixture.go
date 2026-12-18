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
#include "testdata/injection_native_fixture.h"
*/
import "C"

import "unsafe"

// injectionFixtureHandle is the DCGM handle the injection fixture accepts.
const injectionFixtureHandle = C.INJECTION_FIXTURE_HANDLE_ID

// injectionFixtureFirstID is the ID the fixture gives the first fake entity.
const injectionFixtureFirstID = C.INJECTION_FIXTURE_FIRST_ID

// injectRequest is the injection request the fixture last received.
type injectRequest struct {
	Entity    GroupEntityPair
	FieldID   Short
	FieldType uint
	Timestamp int64
	Status    int
	Int64     int64
	Float64   float64
	String    string
}

// linkStateRequest is the link-state request the fixture last received.
type linkStateRequest struct {
	Entity GroupEntityPair
	LinkID uint
	State  Link_State
	Unused uint
}

// resetInjectionFixture clears recorded requests, calls and selected results.
func resetInjectionFixture() {
	C.dcgmInjectionFixtureReset()
}

// setInjectionFixtureResult sets the status every later fixture call returns,
// until resetInjectionFixture.
func setInjectionFixtureResult(status int) {
	C.dcgmInjectionFixtureSetResult(C.int(status))
}

// setInjectionFixtureReturnedCount makes fake creation report count entities
// in its response, whatever the request asked for.
func setInjectionFixtureReturnedCount(count uint) {
	C.dcgmInjectionFixtureSetReturnedCount(C.uint(count))
}

// injectionFixtureCallLog returns one letter per native call, in order:
// c for fake creation, i for injection and l for link state.
func injectionFixtureCallLog() string {
	return C.GoString(C.dcgmInjectionFixtureCallLog())
}

// injectionFixtureCreateRequest returns the entities in the last fake
// creation request.
func injectionFixtureCreateRequest() []MigHierarchyInfo {
	count := uint(C.dcgmInjectionFixtureCreateRequestCount())
	entities := make([]MigHierarchyInfo, 0, count)
	for i := range count {
		entry := C.dcgmInjectionFixtureCreateRequestEntry(C.uint(i))
		entities = append(entities, MigHierarchyInfo{
			Entity:       GroupEntityPair{EntityGroupId: Field_Entity_Group(entry.entity.entityGroupId), EntityId: uint(entry.entity.entityId)},
			Parent:       GroupEntityPair{EntityGroupId: Field_Entity_Group(entry.parent.entityGroupId), EntityId: uint(entry.parent.entityId)},
			SliceProfile: MigProfile(entry.sliceProfile),
		})
	}

	return entities
}

// injectionFixtureInjectRequest returns the last injection request. It decodes
// every union member; the test checks the one its field type selects.
func injectionFixtureInjectRequest() injectRequest {
	value := C.dcgmInjectionFixtureInjectValue()
	union := unsafe.Pointer(&value.value[0])

	return injectRequest{
		Entity: GroupEntityPair{
			EntityGroupId: Field_Entity_Group(C.dcgmInjectionFixtureInjectGroup()),
			EntityId:      uint(C.dcgmInjectionFixtureInjectEntity()),
		},
		FieldID:   Short(value.fieldId),
		FieldType: uint(value.fieldType),
		Timestamp: int64(value.ts),
		Status:    int(value.status),
		Int64:     int64(*(*C.int64_t)(union)),
		Float64:   float64(*(*C.double)(union)),
		String:    C.GoString((*C.char)(union)),
	}
}

// injectionFixtureLinkState returns the last link-state request.
func injectionFixtureLinkState() linkStateRequest {
	request := C.dcgmInjectionFixtureLinkStateRequest()

	return linkStateRequest{
		Entity: GroupEntityPair{EntityGroupId: Field_Entity_Group(request.entityGroupId), EntityId: uint(request.entityId)},
		LinkID: uint(request.linkId),
		State:  Link_State(request.linkState),
		Unused: uint(request.unused),
	}
}

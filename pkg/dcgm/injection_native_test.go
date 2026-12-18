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

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"
)

// dcgmStringBufferBytes is the size of DCGM's string field value, including
// its terminating NUL byte.
const dcgmStringBufferBytes = 256

// setupInjectionNativeFixture links the injection fixture as the loaded
// library with one active session and resets its recorded state.
func setupInjectionNativeFixture(t *testing.T) {
	t.Helper()

	setupLinkedNativeFixture(t, dcgmHandle{handle: injectionFixtureHandle}, 1)
	resetInjectionFixture()
	t.Cleanup(resetInjectionFixture)
}

// replaceInjectionLibrary makes library the loaded DCGM library until the
// test ends. A nil library means no library is loaded.
func replaceInjectionLibrary(t *testing.T, library unsafe.Pointer) {
	t.Helper()

	previous := dcgmLibHandle
	dcgmLibHandle = library
	t.Cleanup(func() { dcgmLibHandle = previous })
}

// requireNativeStatus checks that err wraps a *Error with the given DCGM status.
func requireNativeStatus(t *testing.T, err error, status int) {
	t.Helper()

	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, status, int(native.Code))
	require.False(t, IsFeatureUnavailable(err))
}

// TestInjectEntityFieldValueNativeWritesEachValueType checks that each
// supported value type reaches DCGM in its union member, with the entity, field
// and timestamp unchanged.
func TestInjectEntityFieldValueNativeWritesEachValueType(t *testing.T) {
	longest := strings.Repeat("x", dcgmStringBufferBytes-1)
	tests := []struct {
		name      string
		entity    GroupEntityPair
		fieldID   Short
		fieldType uint
		ts        int64
		value     any
		want      func(t *testing.T, got injectRequest)
	}{
		{
			name:      "int64 on a CPU",
			entity:    GroupEntityPair{EntityGroupId: FE_CPU, EntityId: 3},
			fieldID:   DCGM_FI_DEV_XID_ERROR,
			fieldType: DCGM_FT_INT64,
			ts:        1_700_000_000_000_000,
			value:     int64(-42),
			want:      func(t *testing.T, got injectRequest) { require.Equal(t, int64(-42), got.Int64) },
		},
		{
			name:      "float64 on a CPU core",
			entity:    GroupEntityPair{EntityGroupId: FE_CPU_CORE, EntityId: 9},
			fieldID:   DCGM_FI_DEV_CPU_UTIL_RATIO,
			fieldType: DCGM_FT_DOUBLE,
			ts:        0,
			value:     0.75,
			want:      func(t *testing.T, got injectRequest) { require.InDelta(t, 0.75, got.Float64, 0) },
		},
		{
			name:      "string on a switch",
			entity:    GroupEntityPair{EntityGroupId: FE_SWITCH, EntityId: 2},
			fieldID:   DCGM_FI_SYSTEM_DRIVER_VERSION,
			fieldType: DCGM_FT_STRING,
			ts:        17,
			value:     "999.99",
			want:      func(t *testing.T, got injectRequest) { require.Equal(t, "999.99", got.String) },
		},
		{
			name:      "empty string",
			entity:    GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 0},
			fieldID:   DCGM_FI_SYSTEM_DRIVER_VERSION,
			fieldType: DCGM_FT_STRING,
			value:     "",
			want:      func(t *testing.T, got injectRequest) { require.Empty(t, got.String) },
		},
		{
			name:      "largest entity ID",
			entity:    GroupEntityPair{EntityGroupId: FE_CPU, EntityId: math.MaxUint32},
			fieldID:   DCGM_FI_DEV_XID_ERROR,
			fieldType: DCGM_FT_INT64,
			value:     int64(1),
			want:      func(t *testing.T, got injectRequest) { require.Equal(t, int64(1), got.Int64) },
		},
		{
			name:      "longest string DCGM accepts",
			entity:    GroupEntityPair{EntityGroupId: FE_GPU_I, EntityId: 5},
			fieldID:   DCGM_FI_SYSTEM_DRIVER_VERSION,
			fieldType: DCGM_FT_STRING,
			value:     longest,
			want:      func(t *testing.T, got injectRequest) { require.Equal(t, longest, got.String) },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setupInjectionNativeFixture(t)

			require.NoError(t, InjectEntityFieldValue(tc.entity, tc.fieldID, tc.fieldType, tc.ts, tc.value))

			got := injectionFixtureInjectRequest()
			require.Equal(t, "i", injectionFixtureCallLog())
			require.Equal(t, tc.entity, got.Entity)
			require.Equal(t, tc.fieldID, got.FieldID)
			require.Equal(t, tc.fieldType, got.FieldType)
			require.Equal(t, tc.ts, got.Timestamp)
			tc.want(t, got)
		})
	}
}

// TestInjectEntityFieldValueNativeRejectsValuesBeforeNativeCall checks that a
// value that does not match its field type, a string DCGM cannot hold, or an
// entity group or ID that does not fit in 32 bits fails without a native call.
func TestInjectEntityFieldValueNativeRejectsValuesBeforeNativeCall(t *testing.T) {
	gpuOne := GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 1}
	tests := []struct {
		name      string
		entity    GroupEntityPair
		fieldType uint
		value     any
		wantError string
	}{
		{"float64 for an int64 field", gpuOne, DCGM_FT_INT64, 1.5, "requires int64, got float64"},
		{"int for an int64 field", gpuOne, DCGM_FT_INT64, 7, "requires int64, got int"},
		{"int64 for a double field", gpuOne, DCGM_FT_DOUBLE, int64(7), "requires float64, got int64"},
		{"float32 for a double field", gpuOne, DCGM_FT_DOUBLE, float32(1.5), "requires float64, got float32"},
		{"int64 for a string field", gpuOne, DCGM_FT_STRING, int64(7), "requires string, got int64"},
		{"nil for a string field", gpuOne, DCGM_FT_STRING, nil, "requires string, got <nil>"},
		{"binary field", gpuOne, DCGM_FT_BINARY, []byte{1}, "unsupported field type"},
		{"timestamp field", gpuOne, DCGM_FT_TIMESTAMP, int64(7), "unsupported field type"},
		{"string over the limit", gpuOne, DCGM_FT_STRING, strings.Repeat("x", dcgmStringBufferBytes), "maximum length is 255 bytes"},
		{"string with a NUL byte", gpuOne, DCGM_FT_STRING, "a\x00b", "NUL byte"},
		{"entity ID over 32 bits", GroupEntityPair{EntityGroupId: FE_GPU, EntityId: math.MaxUint32 + 1}, DCGM_FT_INT64, int64(7), "inject field 150 for GPU 4294967296: entity ID exceeds uint32"},
		{"entity group over 32 bits", GroupEntityPair{EntityGroupId: 1<<32 + FE_GPU, EntityId: 1}, DCGM_FT_INT64, int64(7), "inject field 150 for entity group 4294967297: entity group exceeds uint32"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setupInjectionNativeFixture(t)

			err := InjectEntityFieldValue(tc.entity, DCGM_FI_DEV_GPU_TEMP, tc.fieldType, 0, tc.value)

			require.ErrorContains(t, err, tc.wantError)
			var native *Error
			require.NotErrorAs(t, err, &native)
			require.False(t, IsFeatureUnavailable(err))
			require.Empty(t, injectionFixtureCallLog(), "a rejected value must not reach DCGM")
		})
	}
}

// TestInjectEntityFieldValueNativeKeepsDCGMStatus checks that a DCGM rejection
// returns the DCGM status in a *Error.
func TestInjectEntityFieldValueNativeKeepsDCGMStatus(t *testing.T) {
	setupInjectionNativeFixture(t)
	setInjectionFixtureResult(DCGM_ST_NOT_SUPPORTED)

	err := InjectEntityFieldValue(GroupEntityPair{EntityGroupId: FE_CPU, EntityId: 0}, DCGM_FI_DEV_GPU_TEMP, DCGM_FT_INT64, 0, int64(40))

	requireNativeStatus(t, err, DCGM_ST_NOT_SUPPORTED)
	require.ErrorContains(t, err, "inject field 150 for CPU 0")
	require.Equal(t, "i", injectionFixtureCallLog())
}

// TestInjectFieldValueNativeTargetsGPUAndDropsStatus checks that the GPU form
// injects into a GPU entity and sends no caller status.
func TestInjectFieldValueNativeTargetsGPUAndDropsStatus(t *testing.T) {
	setupInjectionNativeFixture(t)

	require.NoError(t, InjectFieldValue(7, DCGM_FI_DEV_GPU_TEMP, DCGM_FT_DOUBLE, DCGM_ST_GENERIC_ERROR, 23, 41.5))

	got := injectionFixtureInjectRequest()
	require.Equal(t, "i", injectionFixtureCallLog())
	require.Equal(t, GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 7}, got.Entity)
	require.Equal(t, DCGM_FI_DEV_GPU_TEMP, got.FieldID)
	require.Equal(t, DCGM_FT_DOUBLE, got.FieldType)
	require.Equal(t, int64(23), got.Timestamp)
	require.InDelta(t, 41.5, got.Float64, 0)
	require.Zero(t, got.Status, "DCGM does not store a caller status")
}

// TestSetEntityNvLinkLinkStateNativeAcceptsGPUAndSwitch checks that GPU and
// NVSwitch requests reach DCGM unchanged.
func TestSetEntityNvLinkLinkStateNativeAcceptsGPUAndSwitch(t *testing.T) {
	tests := []struct {
		name   string
		entity GroupEntityPair
		linkID uint
		state  Link_State
	}{
		{"GPU link down", GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 1}, 4, LS_DOWN},
		{"switch link up", GroupEntityPair{EntityGroupId: FE_SWITCH, EntityId: 6}, 17, LS_UP},
		{"switch link disabled", GroupEntityPair{EntityGroupId: FE_SWITCH, EntityId: 0}, 0, LS_DISABLED},
		{"last GPU link", GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 2}, 35, LS_UP},
		{"last switch link", GroupEntityPair{EntityGroupId: FE_SWITCH, EntityId: 3}, 255, LS_DOWN},
		{"largest switch ID", GroupEntityPair{EntityGroupId: FE_SWITCH, EntityId: math.MaxUint32}, 1, LS_UP},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setupInjectionNativeFixture(t)

			require.NoError(t, SetEntityNvLinkLinkState(tc.entity, tc.linkID, tc.state))

			require.Equal(t, "l", injectionFixtureCallLog())
			require.Equal(t, linkStateRequest{Entity: tc.entity, LinkID: tc.linkID, State: tc.state}, injectionFixtureLinkState())
		})
	}
}

// TestSetEntityNvLinkLinkStateNativeRejectsBeforeNativeCall checks that other
// entity groups, entity IDs over 32 bits, unknown states and oversized link IDs
// fail without a native call.
func TestSetEntityNvLinkLinkStateNativeRejectsBeforeNativeCall(t *testing.T) {
	tests := []struct {
		name      string
		entity    GroupEntityPair
		linkID    uint
		state     Link_State
		wantError string
	}{
		{"CPU", GroupEntityPair{EntityGroupId: FE_CPU}, 0, LS_UP, "not a GPU or NVSwitch"},
		{"CPU core", GroupEntityPair{EntityGroupId: FE_CPU_CORE}, 0, LS_UP, "not a GPU or NVSwitch"},
		{"GPU instance", GroupEntityPair{EntityGroupId: FE_GPU_I}, 0, LS_UP, "not a GPU or NVSwitch"},
		{"compute instance", GroupEntityPair{EntityGroupId: FE_GPU_CI}, 0, LS_UP, "not a GPU or NVSwitch"},
		{"link", GroupEntityPair{EntityGroupId: FE_LINK}, 0, LS_UP, "not a GPU or NVSwitch"},
		{"ConnectX", GroupEntityPair{EntityGroupId: FE_CONNECTX}, 0, LS_UP, "not a GPU or NVSwitch"},
		{"unknown state", GroupEntityPair{EntityGroupId: FE_SWITCH}, 0, LS_UP + 1, "unknown link state"},
		{"GPU link past the last", GroupEntityPair{EntityGroupId: FE_GPU}, 36, LS_UP, "link ID 36 is out of range"},
		{"switch link past the last", GroupEntityPair{EntityGroupId: FE_SWITCH}, 256, LS_UP, "link ID 256 is out of range"},
		{"switch ID over 32 bits", GroupEntityPair{EntityGroupId: FE_SWITCH, EntityId: math.MaxUint32 + 1}, 0, LS_UP, "NvSwitch ID 4294967296 exceeds uint32"},
		{"link ID over 32 bits", GroupEntityPair{EntityGroupId: FE_GPU}, math.MaxUint32 + 1, LS_UP, "is out of range"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setupInjectionNativeFixture(t)

			err := SetEntityNvLinkLinkState(tc.entity, tc.linkID, tc.state)

			require.ErrorContains(t, err, "set NvLink link state: ")
			require.ErrorContains(t, err, tc.wantError)
			require.False(t, IsFeatureUnavailable(err))
			require.Empty(t, injectionFixtureCallLog(), "a rejected request must not reach DCGM")
		})
	}
}

// TestSetEntityNvLinkLinkStateNativeKeepsDCGMStatus checks that a DCGM
// rejection returns the DCGM status in a *Error.
func TestSetEntityNvLinkLinkStateNativeKeepsDCGMStatus(t *testing.T) {
	setupInjectionNativeFixture(t)
	setInjectionFixtureResult(DCGM_ST_NOT_SUPPORTED)

	err := SetEntityNvLinkLinkState(GroupEntityPair{EntityGroupId: FE_SWITCH, EntityId: 2}, 3, LS_DOWN)

	requireNativeStatus(t, err, DCGM_ST_NOT_SUPPORTED)
	require.ErrorContains(t, err, "set NvLink link 3 state for NvSwitch 2: ")
	require.Equal(t, "l", injectionFixtureCallLog())
}

// TestCreateFakeEntitiesNativeReturnsIDsInOrder checks that every requested
// entity reaches DCGM and the IDs come back in request order.
func TestCreateFakeEntitiesNativeReturnsIDsInOrder(t *testing.T) {
	setupInjectionNativeFixture(t)
	entities := []MigHierarchyInfo{
		{Entity: GroupEntityPair{EntityGroupId: FE_GPU}},
		{Entity: GroupEntityPair{EntityGroupId: FE_GPU_I}, Parent: GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 4}, SliceProfile: MigProfileGPUInstanceSlice1},
		{Entity: GroupEntityPair{EntityGroupId: FE_CPU_CORE}, Parent: GroupEntityPair{EntityGroupId: FE_CPU, EntityId: math.MaxUint32}},
	}

	ids, err := CreateFakeEntities(entities)

	require.NoError(t, err)
	require.Equal(t, []uint{injectionFixtureFirstID, injectionFixtureFirstID + 1, injectionFixtureFirstID + 2}, ids)
	require.Equal(t, entities, injectionFixtureCreateRequest())
	require.Equal(t, "c", injectionFixtureCallLog())
}

// TestCreateFakeEntitiesNativeAcceptsDCGMLimit checks that a request of exactly
// DCGM's limit is sent whole.
func TestCreateFakeEntitiesNativeAcceptsDCGMLimit(t *testing.T) {
	setupInjectionNativeFixture(t)

	ids, err := CreateFakeEntities(make([]MigHierarchyInfo, maxFakeEntities))

	require.NoError(t, err)
	require.Len(t, ids, maxFakeEntities)
	require.Equal(t, uint(injectionFixtureFirstID+maxFakeEntities-1), ids[maxFakeEntities-1])
}

// TestCreateFakeEntitiesNativeRejectsBeforeNativeCall checks that an oversized
// request, an entity or parent group or ID that does not fit in 32 bits, or an
// empty request makes no native call.
func TestCreateFakeEntitiesNativeRejectsBeforeNativeCall(t *testing.T) {
	setupInjectionNativeFixture(t)

	ids, err := CreateFakeEntities(make([]MigHierarchyInfo, maxFakeEntities+1))
	require.ErrorContains(t, err, "create fake entities: ")
	require.ErrorContains(t, err, "DCGM accepts at most")
	require.Nil(t, ids)

	for _, entity := range []MigHierarchyInfo{
		{Entity: GroupEntityPair{EntityGroupId: FE_GPU, EntityId: math.MaxUint32 + 1}},
		{Entity: GroupEntityPair{EntityGroupId: FE_GPU_I}, Parent: GroupEntityPair{EntityGroupId: FE_GPU, EntityId: math.MaxUint32 + 1}},
		{Entity: GroupEntityPair{EntityGroupId: 1<<32 + FE_GPU}},
		{Entity: GroupEntityPair{EntityGroupId: FE_GPU_I}, Parent: GroupEntityPair{EntityGroupId: 1<<32 + FE_GPU}},
	} {
		ids, err = CreateFakeEntities([]MigHierarchyInfo{{Entity: GroupEntityPair{EntityGroupId: FE_GPU}}, entity})
		require.ErrorContains(t, err, "create fake entities: entity 1 or its parent has a group or ID that exceeds uint32")
		require.Nil(t, ids)
	}

	ids, err = CreateFakeEntities(nil)
	require.NoError(t, err)
	require.Empty(t, ids)
	require.Empty(t, injectionFixtureCallLog(), "no rejected or empty request should reach DCGM")
}

// TestCreateFakeEntitiesNativeChecksReturnedCount checks that a response whose
// count differs from the request fails before its IDs are read.
func TestCreateFakeEntitiesNativeChecksReturnedCount(t *testing.T) {
	for _, returned := range []uint{0, 1, 3, maxFakeEntities + 1, math.MaxUint32} {
		t.Run(fmt.Sprintf("returned %d", returned), func(t *testing.T) {
			setupInjectionNativeFixture(t)
			setInjectionFixtureReturnedCount(returned)

			ids, err := CreateFakeEntities(make([]MigHierarchyInfo, 2))

			require.ErrorContains(t, err, "entities for 2 requested")
			require.Nil(t, ids)
			require.Equal(t, "c", injectionFixtureCallLog())
		})
	}
}

// TestCreateFakeEntitiesNativeKeepsDCGMStatus checks that a DCGM rejection
// returns the DCGM status in a *Error.
func TestCreateFakeEntitiesNativeKeepsDCGMStatus(t *testing.T) {
	setupInjectionNativeFixture(t)
	setInjectionFixtureResult(DCGM_ST_NOT_SUPPORTED)

	ids, err := CreateFakeEntities([]MigHierarchyInfo{{Entity: GroupEntityPair{EntityGroupId: FE_GPU}}})

	requireNativeStatus(t, err, DCGM_ST_NOT_SUPPORTED)
	require.ErrorContains(t, err, "create fake entities: ")
	require.Nil(t, ids)
	require.Equal(t, "c", injectionFixtureCallLog())
}

// TestInjectionAPIsNativeReportMissingSymbols checks that each test API reports
// an unavailable feature, without a native call, when no library is loaded or
// the library lacks its symbol.
func TestInjectionAPIsNativeReportMissingSymbols(t *testing.T) {
	calls := []struct {
		name   string
		symbol string
		call   func() error
	}{
		{
			name:   "InjectEntityFieldValue",
			symbol: "dcgmInjectEntityFieldValue",
			call: func() error {
				return InjectEntityFieldValue(GroupEntityPair{EntityGroupId: FE_CPU}, DCGM_FI_DEV_GPU_TEMP, DCGM_FT_INT64, 0, int64(1))
			},
		},
		{
			name:   "InjectFieldValue",
			symbol: "dcgmInjectEntityFieldValue",
			call:   func() error { return InjectFieldValue(0, DCGM_FI_DEV_GPU_TEMP, DCGM_FT_INT64, 0, 0, int64(1)) },
		},
		{
			name:   "SetEntityNvLinkLinkState",
			symbol: "dcgmSetEntityNvLinkLinkState",
			call:   func() error { return SetEntityNvLinkLinkState(GroupEntityPair{EntityGroupId: FE_SWITCH}, 0, LS_DOWN) },
		},
		{
			name:   "CreateFakeEntities",
			symbol: "dcgmCreateFakeEntities",
			call: func() error {
				_, err := CreateFakeEntities([]MigHierarchyInfo{{Entity: GroupEntityPair{EntityGroupId: FE_GPU}}})
				return err
			},
		},
	}
	libraries := []struct {
		name string
		open func(t *testing.T) unsafe.Pointer
	}{
		{name: "no library", open: func(*testing.T) unsafe.Pointer { return nil }},
		{name: "library without the symbol", open: openLibraryWithoutDCGM},
	}

	for _, library := range libraries {
		for _, tc := range calls {
			t.Run(library.name+"/"+tc.name, func(t *testing.T) {
				setupInjectionNativeFixture(t)
				replaceInjectionLibrary(t, library.open(t))

				err := tc.call()

				var unavailable *FeatureUnavailableError
				require.ErrorAs(t, err, &unavailable)
				require.Equal(t, tc.symbol, unavailable.Symbol)
				var native *Error
				require.NotErrorAs(t, err, &native)
				require.Empty(t, injectionFixtureCallLog(), "a missing symbol must not reach DCGM")
			})
		}
	}
}

// TestInjectionAPIsNativeFunctionNotFound checks that DCGM_ST_FUNCTION_NOT_FOUND
// from DCGM, as an older host engine returns it, reports an unavailable feature
// and keeps the DCGM status.
func TestInjectionAPIsNativeFunctionNotFound(t *testing.T) {
	tests := []struct {
		name   string
		symbol string
		calls  string
		call   func() error
	}{
		{
			name:   "InjectEntityFieldValue",
			symbol: "dcgmInjectEntityFieldValue",
			calls:  "i",
			call: func() error {
				return InjectEntityFieldValue(GroupEntityPair{EntityGroupId: FE_GPU}, DCGM_FI_DEV_GPU_TEMP, DCGM_FT_INT64, 0, int64(1))
			},
		},
		{
			name:   "SetEntityNvLinkLinkState",
			symbol: "dcgmSetEntityNvLinkLinkState",
			calls:  "l",
			call:   func() error { return SetEntityNvLinkLinkState(GroupEntityPair{EntityGroupId: FE_SWITCH}, 0, LS_DOWN) },
		},
		{
			name:   "CreateFakeEntities",
			symbol: "dcgmCreateFakeEntities",
			calls:  "c",
			call: func() error {
				_, err := CreateFakeEntities([]MigHierarchyInfo{{Entity: GroupEntityPair{EntityGroupId: FE_GPU}}})
				return err
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setupInjectionNativeFixture(t)
			setInjectionFixtureResult(DCGM_ST_FUNCTION_NOT_FOUND)

			err := tc.call()

			var unavailable *FeatureUnavailableError
			require.ErrorAs(t, err, &unavailable)
			require.Equal(t, tc.symbol, unavailable.Symbol)
			var native *Error
			require.ErrorAs(t, err, &native)
			require.Equal(t, DCGM_ST_FUNCTION_NOT_FOUND, int(native.Code))
			require.Equal(t, tc.calls, injectionFixtureCallLog())
		})
	}
}

// openLibraryWithoutDCGM opens the system math library, which exports no DCGM
// symbols, and closes it when the test ends.
func openLibraryWithoutDCGM(t *testing.T) unsafe.Pointer {
	t.Helper()

	library := openNativeFixtureLibrary("libm.so.6")
	require.NotNil(t, library, "open the system math library")
	t.Cleanup(func() { require.Zero(t, closeNativeFixtureLibrary(library)) })

	return library
}

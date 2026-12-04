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
void dcgmNativeFieldFixtureReset(void);
*/
import "C"

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	nativeFieldValueVersion1 = uint(0x01001018)
	nativeFieldValueVersion2 = uint(0x02001020)
)

var nativeFieldIDs = []Short{DCGM_FI_DEV_GPU_TEMP_CELSIUS, DCGM_FI_DEV_XID_ERROR}

// setupNativeFieldFixture installs the fixture handle and resets field state around the test.
func setupNativeFieldFixture(t *testing.T) {
	t.Helper()
	setupLinkedNativeFixture(t, dcgmHandle{handle: 0x12345678}, 1)
	C.dcgmNativeFieldFixtureReset()
	t.Cleanup(func() { C.dcgmNativeFieldFixtureReset() })
}

// requireNativeFieldError checks the native field status and its message.
func requireNativeFieldError(t *testing.T, err error, code int, message string) {
	t.Helper()
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, code, int(native.Code))
	require.Equal(t, message, native.Error())
}

// requireNativeFieldValueV1 checks the data and metadata of a device field value.
func requireNativeFieldValueV1(t *testing.T, value FieldValue_v1, fieldID Short, status int, ts, number int64) {
	t.Helper()
	require.Equal(t, nativeFieldValueVersion1, value.Version)
	require.Equal(t, fieldID, value.FieldID)
	require.Equal(t, uint(DCGM_FT_INT64), value.FieldType)
	require.Equal(t, status, value.Status)
	require.Equal(t, ts, value.TS)
	require.Equal(t, number, value.Int64())
}

// requireNativeFieldValueV2 checks that an entity field value retains its identity and data.
func requireNativeFieldValueV2(t *testing.T, value FieldValue_v2, entity GroupEntityPair, fieldID Short,
	status int, ts, number int64,
) {
	t.Helper()
	require.Equal(t, nativeFieldValueVersion2, value.Version)
	require.Equal(t, entity.EntityGroupId, value.EntityGroupId)
	require.Equal(t, uint(entity.EntityId), value.EntityID)
	require.Equal(t, fieldID, value.FieldID)
	require.Equal(t, uint(DCGM_FT_INT64), value.FieldType)
	require.Equal(t, status, value.Status)
	require.Equal(t, ts, value.TS)
	require.Equal(t, number, value.Int64())
}

// TestNativeLatestFieldReads checks device, entity, and batch field reads across the native boundary.
func TestNativeLatestFieldReads(t *testing.T) {
	setupNativeFieldFixture(t)

	deviceValues, err := GetLatestValuesForFields(2, nativeFieldIDs)
	require.NoError(t, err)
	require.Len(t, deviceValues, 2)
	requireNativeFieldValueV1(t, deviceValues[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_OK),
		1700000000000200, 20150)
	requireNativeFieldValueV1(t, deviceValues[1], DCGM_FI_DEV_XID_ERROR, int(DCGM_ST_NOT_CONFIGURED),
		1700000000000201, 20230)

	secondDeviceValues, err := GetLatestValuesForFields(7, nativeFieldIDs)
	require.NoError(t, err)
	require.Len(t, secondDeviceValues, 2)
	requireNativeFieldValueV1(t, secondDeviceValues[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_OK),
		1700000000000700, 70150)
	requireNativeFieldValueV1(t, secondDeviceValues[1], DCGM_FI_DEV_XID_ERROR, int(DCGM_ST_NOT_CONFIGURED),
		1700000000000701, 70230)
	requireNativeFieldValueV1(t, deviceValues[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_OK),
		1700000000000200, 20150)
	requireNativeFieldValueV1(t, deviceValues[1], DCGM_FI_DEV_XID_ERROR, int(DCGM_ST_NOT_CONFIGURED),
		1700000000000201, 20230)

	values, err := EntityGetLatestValues(FE_GPU, 4, nativeFieldIDs)
	require.NoError(t, err)
	require.Len(t, values, 2)
	requireNativeFieldValueV1(t, values[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_OK),
		1700000001000000, 40150)
	requireNativeFieldValueV1(t, values[1], DCGM_FI_DEV_XID_ERROR, int(DCGM_ST_OK),
		1700000001000001, 40230)

	_, err = GetLatestValuesForFields(51, nativeFieldIDs)
	requireNativeFieldError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	_, err = EntityGetLatestValues(FE_GPU, 51, nativeFieldIDs)
	requireNativeFieldError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")

	entities := []GroupEntityPair{
		{EntityGroupId: FE_GPU, EntityId: 2},
		{EntityGroupId: FE_GPU, EntityId: 9},
		{EntityGroupId: FE_SWITCH, EntityId: 4},
	}
	liveValues, err := EntitiesGetLatestValues(entities, nativeFieldIDs, DCGM_FV_FLAG_LIVE_DATA)
	require.NoError(t, err)
	require.Len(t, liveValues, 6)

	cachedValues, err := EntitiesGetLatestValues(entities, nativeFieldIDs, 0)
	require.NoError(t, err)
	require.Len(t, cachedValues, 6)

	wantStatuses := []int{
		int(DCGM_ST_OK), int(DCGM_ST_NOT_CONFIGURED),
		int(DCGM_ST_OK), int(DCGM_ST_NOT_CONFIGURED),
		int(DCGM_ST_NOT_CONFIGURED), int(DCGM_ST_NOT_CONFIGURED),
	}
	wantTimestamps := []int64{
		1700000002000000, 1700000002000001, 1700000002000002,
		1700000002000003, 1700000002000004, 1700000002000005,
	}
	wantLiveNumbers := []int64{110350, 110430, 111050, 111130, 110550, 110630}
	wantCachedNumbers := []int64{100350, 100430, 101050, 101130, 100550, 100630}
	for index := range liveValues {
		entity := entities[index/len(nativeFieldIDs)]
		fieldID := nativeFieldIDs[index%len(nativeFieldIDs)]
		requireNativeFieldValueV2(t, liveValues[index], entity, fieldID, wantStatuses[index],
			wantTimestamps[index], wantLiveNumbers[index])
		requireNativeFieldValueV2(t, cachedValues[index], entity, fieldID, wantStatuses[index],
			wantTimestamps[index], wantCachedNumbers[index])
	}

	rejectedEntities := []GroupEntityPair{
		{EntityGroupId: FE_GPU, EntityId: 3},
		{EntityGroupId: FE_SWITCH, EntityId: 6},
	}
	failedValues, err := EntitiesGetLatestValues(rejectedEntities, nativeFieldIDs, DCGM_FV_FLAG_LIVE_DATA)
	require.Nil(t, failedValues)
	requireNativeFieldError(t, err, int(DCGM_ST_VER_MISMATCH), "fixture unexpected status")
}

// TestNativeFieldHistoryRead checks bounded and unbounded reads, including invalid native counts.
func TestNativeFieldHistoryRead(t *testing.T) {
	setupNativeFieldFixture(t)

	start := time.Unix(1700000000, 123456000)
	end := time.Unix(1700000120, 654321000)
	values, err := GetMultipleValuesForField(6, DCGM_FI_DEV_GPU_TEMP_CELSIUS, 3, start, end)
	require.NoError(t, err)
	require.Len(t, values, 2)
	requireNativeFieldValueV1(t, values[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_OK),
		1700000000123456, 601)
	requireNativeFieldValueV1(t, values[1], DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_NOT_CONFIGURED),
		1700000120654321, 602)

	openBounds, err := GetMultipleValuesForField(7, DCGM_FI_DEV_GPU_TEMP_CELSIUS, 3, time.Time{}, time.Time{})
	require.NoError(t, err)
	require.Len(t, openBounds, 1)
	requireNativeFieldValueV1(t, openBounds[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_OK),
		1700000000999000, 701)
	requireNativeFieldValueV1(t, values[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_OK),
		1700000000123456, 601)
	requireNativeFieldValueV1(t, values[1], DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_NOT_CONFIGURED),
		1700000120654321, 602)

	invalidCount, err := GetMultipleValuesForField(99, DCGM_FI_DEV_GPU_TEMP_CELSIUS, 2, time.Time{}, time.Time{})
	require.Nil(t, invalidCount)
	require.ErrorContains(t, err, "DCGM returned 3 field values, expected between 0 and 2")

	_, err = GetMultipleValuesForField(51, DCGM_FI_DEV_GPU_TEMP_CELSIUS, 3, start, end)
	requireNativeFieldError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
}

// TestNativeFieldGroupAndWatchAdapters exercises the field group and group watch lifecycle.
func TestNativeFieldGroupAndWatchAdapters(t *testing.T) {
	setupNativeFieldFixture(t)

	fieldGroup, err := FieldGroupCreate("fixture field group", nativeFieldIDs)
	require.NoError(t, err)
	require.Equal(t, uintptr(61), fieldGroup.GetHandle())

	refreshGroup := GroupHandle{handle: 41}
	require.NoError(t, WatchFieldsWithGroupEx(fieldGroup, refreshGroup, 1234567, 12.5, 7))
	require.NoError(t, UnwatchFields(fieldGroup, refreshGroup))

	noRefreshGroup := GroupHandle{handle: 42}
	require.NoError(t, WatchFieldsWithGroupExNoRefresh(fieldGroup, noRefreshGroup, 1234567, 12.5, 7))
	require.NoError(t, UnwatchFields(fieldGroup, noRefreshGroup))

	err = WatchFieldsWithGroupExNoRefresh(fieldGroup, GroupHandle{handle: 51}, 1234567, 12.5, 7)
	requireNativeFieldError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	err = UnwatchFields(fieldGroup, GroupHandle{handle: 51})
	requireNativeFieldError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	require.NoError(t, FieldGroupDestroy(fieldGroup))

	_, err = FieldGroupCreate("fixture rejected field group", nativeFieldIDs)
	requireNativeFieldError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	err = FieldGroupDestroy(fieldGroup)
	requireNativeFieldError(t, err, int(DCGM_ST_BADPARAM), "fixture request mismatch")
}

// TestNativeSingleFieldWatchAdapters exercises watch and unwatch for a single device field.
func TestNativeSingleFieldWatchAdapters(t *testing.T) {
	setupNativeFieldFixture(t)

	updateFrequency := 1234567 * time.Microsecond
	maxKeepAge := 4500 * time.Millisecond
	require.NoError(t, WatchFieldValue(17, DCGM_FI_DEV_GPU_TEMP_CELSIUS, updateFrequency, maxKeepAge, 9))
	require.NoError(t, UnwatchFieldValue(17, DCGM_FI_DEV_GPU_TEMP_CELSIUS, true))
	require.NoError(t, WatchFieldValue(17, DCGM_FI_DEV_GPU_TEMP_CELSIUS, updateFrequency, maxKeepAge, 9))
	require.NoError(t, UnwatchFieldValue(17, DCGM_FI_DEV_GPU_TEMP_CELSIUS, false))

	err := WatchFieldValue(51, DCGM_FI_DEV_GPU_TEMP_CELSIUS, updateFrequency, maxKeepAge, 9)
	requireNativeFieldError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	err = UnwatchFieldValue(51, DCGM_FI_DEV_GPU_TEMP_CELSIUS, true)
	requireNativeFieldError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
}

// TestNativeGetValuesSinceCallbackBatches checks that the adapter delivers each native callback batch.
func TestNativeGetValuesSinceCallbackBatches(t *testing.T) {
	setupNativeFieldFixture(t)

	fieldGroup, err := FieldGroupCreate("fixture field group", nativeFieldIDs)
	require.NoError(t, err)
	since := time.Unix(1700000000, 123456000)
	firstValues, firstCursor, err := GetValuesSince(GroupHandle{handle: 81}, fieldGroup, since)
	require.NoError(t, err)
	require.Len(t, firstValues, 3)
	require.Equal(t, time.UnixMicro(1700000000999999), firstCursor)

	firstEntities := []GroupEntityPair{
		{EntityGroupId: FE_GPU, EntityId: 2},
		{EntityGroupId: FE_GPU, EntityId: 9},
	}
	requireNativeFieldValueV2(t, firstValues[0], firstEntities[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS,
		int(DCGM_ST_OK), 1700000000123457, 8101)
	requireNativeFieldValueV2(t, firstValues[1], firstEntities[0], DCGM_FI_DEV_XID_ERROR,
		int(DCGM_ST_NOT_CONFIGURED), 1700000000123458, 8102)
	requireNativeFieldValueV2(t, firstValues[2], firstEntities[1], DCGM_FI_DEV_GPU_TEMP_CELSIUS,
		int(DCGM_ST_OK), 1700000000123459, 8103)

	secondValues, secondCursor, err := GetValuesSince(GroupHandle{handle: 83}, fieldGroup, since)
	require.NoError(t, err)
	require.Len(t, secondValues, 2)
	require.Equal(t, time.UnixMicro(1700000001999999), secondCursor)
	requireNativeFieldValueV2(t, secondValues[0], GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 9},
		DCGM_FI_DEV_GPU_TEMP_CELSIUS, int(DCGM_ST_OK), 1700000001123457, 8301)
	requireNativeFieldValueV2(t, secondValues[1], GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 2},
		DCGM_FI_DEV_XID_ERROR, int(DCGM_ST_OK), 1700000001123458, 8302)

	failedValues, failedCursor, err := GetValuesSince(GroupHandle{handle: 82}, fieldGroup, since)
	require.Nil(t, failedValues)
	require.Equal(t, time.Time{}, failedCursor)
	requireNativeFieldError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	require.ErrorContains(t, err, "dcgmGetValuesSince_v2")

	requireNativeFieldValueV2(t, firstValues[0], firstEntities[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS,
		int(DCGM_ST_OK), 1700000000123457, 8101)
	requireNativeFieldValueV2(t, firstValues[1], firstEntities[0], DCGM_FI_DEV_XID_ERROR,
		int(DCGM_ST_NOT_CONFIGURED), 1700000000123458, 8102)
	requireNativeFieldValueV2(t, firstValues[2], firstEntities[1], DCGM_FI_DEV_GPU_TEMP_CELSIUS,
		int(DCGM_ST_OK), 1700000000123459, 8103)
	require.NoError(t, FieldGroupDestroy(fieldGroup))
}

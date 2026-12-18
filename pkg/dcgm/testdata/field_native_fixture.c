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

#include "dcgm_agent.h"

#include <stdio.h>
#include <string.h>

/* Set by dcgmNativeFixtureSetGuestVGPU in discovery_native_fixture.c. */
extern int dcgmNativeFixtureGuestVGPU;

#define FIXTURE_HANDLE ((dcgmHandle_t)0x12345678)
#define FIXTURE_FIELD_GROUP ((dcgmFieldGrp_t)61)
#define FIXTURE_REFRESH_GROUP ((dcgmGpuGrp_t)41)
#define FIXTURE_NO_REFRESH_GROUP ((dcgmGpuGrp_t)42)
#define FIXTURE_REJECTED_GROUP ((dcgmGpuGrp_t)51)

static dcgmGpuGrp_t watchedGroup;
static int updateCalls;
static int fieldGroupLive;
static int fieldValueWatchActive;
static int fieldValueWatchCount;
static dcgmFieldValue_v1 valuesSinceBuffer[2];
static int fieldGroupCreateCalls;
static int watchFieldsCalls;
static int updateAllFieldsCalls;
static char deviceInfoReadLog[256];

/* dcgmNativeFieldFixtureReset clears field group and watch state between tests. */
void dcgmNativeFieldFixtureReset(void)
{
    watchedGroup = 0;
    updateCalls = 0;
    fieldGroupLive = 0;
    fieldValueWatchActive = 0;
    fieldValueWatchCount = 0;
    memset(valuesSinceBuffer, 0, sizeof(valuesSinceBuffer));
    fieldGroupCreateCalls = 0;
    watchFieldsCalls = 0;
    updateAllFieldsCalls = 0;
    deviceInfoReadLog[0] = '\0';
    dcgmNativeFixtureGuestVGPU = 0;
}

/* dcgmNativeFieldFixtureWatchCalls reports how many field groups, watches and
   global refreshes were requested since the last reset. */
void dcgmNativeFieldFixtureWatchCalls(int *fieldGroups, int *watches, int *refreshes)
{
    *fieldGroups = fieldGroupCreateCalls;
    *watches = watchFieldsCalls;
    *refreshes = updateAllFieldsCalls;
}

/* dcgmNativeFieldFixtureDeviceInfoReads returns one "flags:entity:fields;" entry
   per device info field read since the last reset. */
const char *dcgmNativeFieldFixtureDeviceInfoReads(void)
{
    return deviceInfoReadLog;
}

/* validFieldList checks that the requested fields match the fixture responses. */
static int validFieldList(const unsigned short *fieldIds, unsigned int count)
{
    return fieldIds != NULL && count == 2 &&
           fieldIds[0] == DCGM_FI_DEV_GPU_TEMP_CELSIUS && fieldIds[1] == DCGM_FI_DEV_XID_ERROR;
}

/* setValueV1 fills a device field result with a known status, timestamp, and value. */
static void setValueV1(dcgmFieldValue_v1 *value, unsigned short fieldId, int status, long long timestamp, long long number)
{
    memset(value, 0, sizeof(*value));
    value->version = dcgmFieldValue_version1;
    value->fieldId = fieldId;
    value->fieldType = DCGM_FT_INT64;
    value->status = status;
    value->ts = timestamp;
    value->value.i64 = number;
}

/* setValueV2 fills an entity field result with its identity and a known value. */
static void setValueV2(dcgmFieldValue_v2 *value, unsigned int entityGroup, unsigned int entityId,
                       unsigned short fieldId, int status, long long timestamp, long long number)
{
    memset(value, 0, sizeof(*value));
    value->version = dcgmFieldValue_version2;
    value->entityGroupId = entityGroup;
    value->entityId = entityId;
    value->fieldId = fieldId;
    value->fieldType = DCGM_FT_INT64;
    value->status = status;
    value->ts = timestamp;
    value->value.i64 = number;
}

/* deviceInfoFieldValue returns the fixture value of a CPU affinity or PCIe link
   field for GPU 11, or -1 when the field is not one GetDeviceInfo reads. In
   guest vGPU mode every such field is DCGM_INT64_NOT_SUPPORTED. */
static long long deviceInfoFieldValue(unsigned short fieldId)
{
    long long value;
    switch (fieldId) {
    case DCGM_FI_DEV_CPU_AFFINITY_0:
        value = 0xff;
        break;
    case DCGM_FI_DEV_CPU_AFFINITY_1:
        value = 0x1;
        break;
    case DCGM_FI_DEV_CPU_AFFINITY_2:
    case DCGM_FI_DEV_CPU_AFFINITY_3:
        value = 0;
        break;
    case DCGM_FI_DEV_PCIE_MAX_LINK_GEN:
        value = 4;
        break;
    case DCGM_FI_DEV_PCIE_MAX_LINK_WIDTH:
        value = 8;
        break;
    default:
        return -1;
    }
    return dcgmNativeFixtureGuestVGPU ? DCGM_INT64_NOT_SUPPORTED : value;
}

/* readDeviceInfoFields answers a GetDeviceInfo field read for GPU 11 and logs
   the request. It returns DCGM_ST_NO_DATA when the request is not one. */
static dcgmReturn_t readDeviceInfoFields(dcgmGroupEntityPair_t entities[], unsigned int entityCount,
                                         unsigned short fields[], unsigned int fieldCount, unsigned int flags,
                                         dcgmFieldValue_v2 values[])
{
    if (entityCount != 1 || entities[0].entityGroupId != DCGM_FE_GPU || entities[0].entityId != 11 ||
        fields == NULL || fieldCount == 0) {
        return DCGM_ST_NO_DATA;
    }
    for (unsigned int i = 0; i < fieldCount; i++) {
        if (deviceInfoFieldValue(fields[i]) < 0) {
            return DCGM_ST_NO_DATA;
        }
    }

    size_t used = strlen(deviceInfoReadLog);
    used += snprintf(deviceInfoReadLog + used, sizeof(deviceInfoReadLog) - used, "%u:%u:", flags,
                     entities[0].entityId);
    for (unsigned int i = 0; i < fieldCount && used < sizeof(deviceInfoReadLog); i++) {
        used += snprintf(deviceInfoReadLog + used, sizeof(deviceInfoReadLog) - used, i == 0 ? "%u" : ",%u",
                         fields[i]);
    }
    if (used < sizeof(deviceInfoReadLog)) {
        snprintf(deviceInfoReadLog + used, sizeof(deviceInfoReadLog) - used, ";");
    }

    for (unsigned int i = 0; i < fieldCount; i++) {
        setValueV2(&values[i], DCGM_FE_GPU, 11, fields[i], DCGM_ST_OK, 1700000003000000LL,
                   deviceInfoFieldValue(fields[i]));
    }
    return DCGM_ST_OK;
}

/* dcgmFieldGroupCreate validates the request and creates the fixture field group. */
dcgmReturn_t dcgmFieldGroupCreate(dcgmHandle_t dcgmHandle, int numFieldIds, const unsigned short *fieldIds,
                                  const char *fieldGroupName, dcgmFieldGrp_t *dcgmFieldGroupId)
{
    fieldGroupCreateCalls++;
    if (dcgmHandle != FIXTURE_HANDLE || fieldGroupName == NULL || dcgmFieldGroupId == NULL ||
        numFieldIds != 2 || fieldIds == NULL || fieldIds[0] != DCGM_FI_DEV_GPU_TEMP_CELSIUS ||
        fieldIds[1] != DCGM_FI_DEV_XID_ERROR || fieldGroupLive) {
        return DCGM_ST_BADPARAM;
    }

    if (strcmp(fieldGroupName, "fixture rejected field group") == 0) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    if (strcmp(fieldGroupName, "fixture field group") != 0) {
        return DCGM_ST_BADPARAM;
    }

    *dcgmFieldGroupId = FIXTURE_FIELD_GROUP;
    fieldGroupLive = 1;
    return DCGM_ST_OK;
}

/* dcgmFieldGroupDestroy releases the fixture field group after its watch stops. */
dcgmReturn_t dcgmFieldGroupDestroy(dcgmHandle_t dcgmHandle, dcgmFieldGrp_t dcgmFieldGroupId)
{
    if (dcgmHandle != FIXTURE_HANDLE) {
        return DCGM_ST_BADPARAM;
    }
    if (dcgmFieldGroupId != FIXTURE_FIELD_GROUP || !fieldGroupLive || watchedGroup != 0) {
        return DCGM_ST_BADPARAM;
    }
    fieldGroupLive = 0;
    return DCGM_ST_OK;
}

/* dcgmWatchFields starts the fixture group watch with the expected options. */
dcgmReturn_t dcgmWatchFields(dcgmHandle_t dcgmHandle, dcgmGpuGrp_t groupId, dcgmFieldGrp_t fieldGroupId,
                             long long updateFreq, double maxKeepAge, int maxKeepSamples)
{
    watchFieldsCalls++;
    if (dcgmHandle != FIXTURE_HANDLE || fieldGroupId != FIXTURE_FIELD_GROUP || !fieldGroupLive || watchedGroup != 0 ||
        updateFreq != 1234567 || maxKeepAge != 12.5 || maxKeepSamples != 7) {
        return DCGM_ST_BADPARAM;
    }

    if (groupId == FIXTURE_REJECTED_GROUP) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    if (groupId != FIXTURE_REFRESH_GROUP && groupId != FIXTURE_NO_REFRESH_GROUP) {
        return DCGM_ST_BADPARAM;
    }

    watchedGroup = groupId;
    updateCalls = 0;
    return DCGM_ST_OK;
}

/* dcgmUnwatchFields clears the fixture group watch. */
dcgmReturn_t dcgmUnwatchFields(dcgmHandle_t dcgmHandle, dcgmGpuGrp_t groupId, dcgmFieldGrp_t fieldGroupId)
{
    if (dcgmHandle != FIXTURE_HANDLE || fieldGroupId != FIXTURE_FIELD_GROUP || !fieldGroupLive) {
        return DCGM_ST_BADPARAM;
    }
    if (groupId == FIXTURE_REJECTED_GROUP) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    if (groupId == FIXTURE_REFRESH_GROUP && watchedGroup == groupId && updateCalls == 1) {
        watchedGroup = 0;
        return DCGM_ST_OK;
    }
    if (groupId == FIXTURE_NO_REFRESH_GROUP && watchedGroup == groupId && updateCalls == 0) {
        watchedGroup = 0;
        return DCGM_ST_OK;
    }
    return DCGM_ST_BADPARAM;
}

/* dcgmUpdateAllFields checks the native refresh request. */
dcgmReturn_t dcgmUpdateAllFields(dcgmHandle_t dcgmHandle, int waitForUpdate)
{
    updateAllFieldsCalls++;
    if (dcgmHandle != FIXTURE_HANDLE || waitForUpdate != 1 || !fieldGroupLive) {
        return DCGM_ST_BADPARAM;
    }
    if (watchedGroup == FIXTURE_REFRESH_GROUP) {
        updateCalls++;
        return updateCalls == 1 ? DCGM_ST_OK : DCGM_ST_BADPARAM;
    }
    if (watchedGroup == FIXTURE_NO_REFRESH_GROUP) {
        updateCalls++;
    }
    return DCGM_ST_BADPARAM;
}

/* dcgmWatchFieldValue starts a watch for the fixture device and field. */
dcgmReturn_t dcgmWatchFieldValue(dcgmHandle_t dcgmHandle, int gpuId, unsigned short fieldId,
                                 long long updateFreq, double maxKeepAge, int maxKeepSamples)
{
    if (dcgmHandle != FIXTURE_HANDLE || fieldId != DCGM_FI_DEV_GPU_TEMP_CELSIUS || updateFreq != 1234567 ||
        maxKeepAge != 4.5 || maxKeepSamples != 9) {
        return DCGM_ST_BADPARAM;
    }
    if (gpuId == 51) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    if (gpuId != 17) {
        return DCGM_ST_BADPARAM;
    }
    if (fieldValueWatchActive || fieldValueWatchCount >= 2) {
        return DCGM_ST_BADPARAM;
    }
    fieldValueWatchActive = 1;
    fieldValueWatchCount++;
    return DCGM_ST_OK;
}

/* dcgmUnwatchFieldValue clears the single-field watch and checks the cache option. */
dcgmReturn_t dcgmUnwatchFieldValue(dcgmHandle_t dcgmHandle, int gpuId, unsigned short fieldId, int clearCache)
{
    if (dcgmHandle != FIXTURE_HANDLE || fieldId != DCGM_FI_DEV_GPU_TEMP_CELSIUS) {
        return DCGM_ST_BADPARAM;
    }
    if (gpuId == 51 && clearCache == 1) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    if (gpuId != 17) {
        return DCGM_ST_BADPARAM;
    }
    if (!fieldValueWatchActive) {
        return DCGM_ST_BADPARAM;
    }
    if ((fieldValueWatchCount == 1 && clearCache == 1) ||
        (fieldValueWatchCount == 2 && clearCache == 0)) {
        fieldValueWatchActive = 0;
        return DCGM_ST_OK;
    }
    return DCGM_ST_BADPARAM;
}

/* dcgmGetLatestValuesForFields returns the requested device field values. */
dcgmReturn_t dcgmGetLatestValuesForFields(dcgmHandle_t dcgmHandle, int gpuId, unsigned short fields[],
                                          unsigned int count, dcgmFieldValue_v1 values[])
{
    if (dcgmHandle != FIXTURE_HANDLE || !validFieldList(fields, count) || values == NULL) {
        return DCGM_ST_BADPARAM;
    }
    if (gpuId == 51) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    if (gpuId != 2 && gpuId != 7) {
        return DCGM_ST_BADPARAM;
    }

    for (unsigned int i = 0; i < count; i++) {
        setValueV1(&values[i], fields[i], i == 0 ? DCGM_ST_OK : DCGM_ST_NOT_CONFIGURED,
                   1700000000000000LL + gpuId * 100 + i, gpuId * 10000LL + fields[i]);
    }
    return DCGM_ST_OK;
}

/* dcgmEntityGetLatestValues returns the fixture values for one entity. */
dcgmReturn_t dcgmEntityGetLatestValues(dcgmHandle_t dcgmHandle, dcgm_field_entity_group_t entityGroup, int entityId,
                                       unsigned short fields[], unsigned int count, dcgmFieldValue_v1 values[])
{
    if (dcgmHandle != FIXTURE_HANDLE || entityGroup != DCGM_FE_GPU || !validFieldList(fields, count) || values == NULL) {
        return DCGM_ST_BADPARAM;
    }
    if (entityId == 51) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    if (entityId != 4) {
        return DCGM_ST_BADPARAM;
    }

    for (unsigned int i = 0; i < count; i++) {
        setValueV1(&values[i], fields[i], DCGM_ST_OK, 1700000001000000LL + i, 40000LL + fields[i]);
    }
    return DCGM_ST_OK;
}

/* dcgmEntitiesGetLatestValues provides distinct cached and live batches. */
dcgmReturn_t dcgmEntitiesGetLatestValues(dcgmHandle_t dcgmHandle, dcgmGroupEntityPair_t entities[],
                                         unsigned int entityCount, unsigned short fields[], unsigned int fieldCount,
                                         unsigned int flags, dcgmFieldValue_v2 values[])
{
    if (dcgmHandle != FIXTURE_HANDLE || entities == NULL || values == NULL ||
        (flags != 0 && flags != DCGM_FV_FLAG_LIVE_DATA)) {
        return DCGM_ST_BADPARAM;
    }

    dcgmReturn_t deviceInfoResult = readDeviceInfoFields(entities, entityCount, fields, fieldCount, flags, values);
    if (deviceInfoResult != DCGM_ST_NO_DATA)
        return deviceInfoResult;

    if (fields != NULL && fieldCount == 1 && fields[0] == DCGM_FI_DEV_PCI_BUS_ID &&
        flags == DCGM_FV_FLAG_LIVE_DATA && entityCount == 2 &&
        entities[0].entityGroupId == DCGM_FE_GPU && entities[1].entityGroupId == DCGM_FE_GPU &&
        entities[1].entityId == 11) {
        if (entities[0].entityId == 6)
            return DCGM_ST_NOT_CONFIGURED;
        if (entities[0].entityId != 7)
            return DCGM_ST_BADPARAM;
        const char *busIds[] = {"00000000:83:00.0", "00000000:c1:00.0"};
        for (unsigned int i = 0; i < entityCount; i++) {
            setValueV2(&values[i], DCGM_FE_GPU, entities[i].entityId, fields[0], DCGM_ST_OK,
                       1700000002000000LL, 0);
            values[i].fieldType = DCGM_FT_STRING;
            strcpy(values[i].value.str, busIds[i]);
        }
        return DCGM_ST_OK;
    }

    if (!validFieldList(fields, fieldCount))
        return DCGM_ST_BADPARAM;

    if (entityCount == 2 && flags == DCGM_FV_FLAG_LIVE_DATA &&
        entities[0].entityGroupId == DCGM_FE_GPU && entities[0].entityId == 3 &&
        entities[1].entityGroupId == DCGM_FE_SWITCH && entities[1].entityId == 6) {
        return DCGM_ST_VER_MISMATCH;
    }

    if (entityCount != 3 ||
        entities[0].entityGroupId != DCGM_FE_GPU || entities[0].entityId != 2 ||
        entities[1].entityGroupId != DCGM_FE_GPU || entities[1].entityId != 9 ||
        entities[2].entityGroupId != DCGM_FE_SWITCH || entities[2].entityId != 4) {
        return DCGM_ST_BADPARAM;
    }

    for (unsigned int entityIndex = 0; entityIndex < entityCount; entityIndex++) {
        for (unsigned int fieldIndex = 0; fieldIndex < fieldCount; fieldIndex++) {
            unsigned int valueIndex = entityIndex * fieldCount + fieldIndex;
            long long base = flags == DCGM_FV_FLAG_LIVE_DATA ? 110000LL : 100000LL;
            int status = fieldIndex == 0 && entities[entityIndex].entityGroupId == DCGM_FE_GPU
                             ? DCGM_ST_OK
                             : DCGM_ST_NOT_CONFIGURED;
            setValueV2(&values[valueIndex], entities[entityIndex].entityGroupId, entities[entityIndex].entityId,
                       fields[fieldIndex], status,
                       1700000002000000LL + valueIndex, base + entities[entityIndex].entityId * 100LL + fields[fieldIndex]);
        }
    }
    return DCGM_ST_OK;
}

/* dcgmGetMultipleValuesForField provides history rows or an invalid native count for error handling. */
dcgmReturn_t dcgmGetMultipleValuesForField(dcgmHandle_t dcgmHandle, int gpuId, unsigned short fieldId, int *count,
                                           long long startTime, long long endTime, dcgmOrder_t order,
                                           dcgmFieldValue_v1 values[])
{
    if (dcgmHandle != FIXTURE_HANDLE || fieldId != DCGM_FI_DEV_GPU_TEMP_CELSIUS || count == NULL ||
        values == NULL || order != DCGM_ORDER_ASCENDING) {
        return DCGM_ST_BADPARAM;
    }
    if (gpuId == 51 && *count == 3 && startTime == 1700000000123456LL && endTime == 1700000120654321LL) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    if ((gpuId == 6 && *count == 3 && startTime == 1700000000123456LL && endTime == 1700000120654321LL) ||
        (gpuId == 7 && *count == 3 && startTime == 0 && endTime == 0)) {
        setValueV1(&values[0], fieldId, DCGM_ST_OK, startTime == 0 ? 1700000000999000LL : startTime, gpuId * 100LL + 1);
        if (gpuId == 6) {
            setValueV1(&values[1], fieldId, DCGM_ST_NOT_CONFIGURED, endTime, gpuId * 100LL + 2);
            *count = 2;
        } else {
            *count = 1;
        }
        return DCGM_ST_OK;
    }
    if (gpuId == 99 && *count == 2 && startTime == 0 && endTime == 0) {
        setValueV1(&values[0], fieldId, DCGM_ST_OK, 1700000000000001LL, 9901);
        setValueV1(&values[1], fieldId, DCGM_ST_OK, 1700000000000002LL, 9902);
        *count = 3;
        return DCGM_ST_OK;
    }
    return DCGM_ST_BADPARAM;
}

/* dcgmGetValuesSince_v2 sends fixture history to the Go adapter in callback batches. */
dcgmReturn_t dcgmGetValuesSince_v2(dcgmHandle_t dcgmHandle, dcgmGpuGrp_t groupId, dcgmFieldGrp_t fieldGroupId,
                                   long long sinceTimestamp, long long *nextSinceTimestamp,
                                   dcgmFieldValueEntityEnumeration_f enumCB, void *userData)
{
    if (dcgmHandle != FIXTURE_HANDLE || fieldGroupId != FIXTURE_FIELD_GROUP || !fieldGroupLive ||
        sinceTimestamp != 1700000000123456LL || nextSinceTimestamp == NULL || enumCB == NULL || userData == NULL) {
        return DCGM_ST_BADPARAM;
    }

    if (groupId == 81) {
        setValueV1(&valuesSinceBuffer[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, DCGM_ST_OK, 1700000000123457LL, 8101);
        setValueV1(&valuesSinceBuffer[1], DCGM_FI_DEV_XID_ERROR, DCGM_ST_NOT_CONFIGURED, 1700000000123458LL, 8102);
        enumCB(DCGM_FE_GPU, 2, valuesSinceBuffer, 2, userData);
        setValueV1(&valuesSinceBuffer[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, DCGM_ST_OK, 1700000000123459LL, 8103);
        enumCB(DCGM_FE_GPU, 9, valuesSinceBuffer, 1, userData);
        *nextSinceTimestamp = 1700000000999999LL;
        return DCGM_ST_OK;
    }
    if (groupId == 83) {
        setValueV1(&valuesSinceBuffer[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, DCGM_ST_OK, 1700000001123457LL, 8301);
        enumCB(DCGM_FE_GPU, 9, valuesSinceBuffer, 1, userData);
        setValueV1(&valuesSinceBuffer[0], DCGM_FI_DEV_XID_ERROR, DCGM_ST_OK, 1700000001123458LL, 8302);
        enumCB(DCGM_FE_GPU, 2, valuesSinceBuffer, 1, userData);
        *nextSinceTimestamp = 1700000001999999LL;
        return DCGM_ST_OK;
    }
    if (groupId == 82) {
        setValueV1(&valuesSinceBuffer[0], DCGM_FI_DEV_GPU_TEMP_CELSIUS, DCGM_ST_OK, 1700000002123457LL, 8201);
        enumCB(DCGM_FE_GPU, 2, valuesSinceBuffer, 1, userData);
        *nextSinceTimestamp = 1700000002999999LL;
        return DCGM_ST_NOT_CONFIGURED;
    }
    return DCGM_ST_BADPARAM;
}

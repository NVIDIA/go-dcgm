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
#include "session_group_native_fixture.h"
#include <string.h>

#define FIXTURE_HANDLE ((dcgmHandle_t)0x12345678)
#define FIXTURE_EMBEDDED_OPTIONS_HANDLE ((dcgmHandle_t)0x76543210)
#define FIXTURE_SUCCESS_GROUP ((dcgmGpuGrp_t)37)
#define FIXTURE_REJECTED_GROUP ((dcgmGpuGrp_t)51)
#define FIXTURE_V2_ADDRESS "/tmp/go-dcgm-native-fixture.sock"
#define FIXTURE_V2_FAILURE_ADDRESS "/tmp/go-dcgm-native-fixture-fail.sock"
#define FIXTURE_V3_ADDRESS "tcp://fixture.invalid:5555"
#define FIXTURE_V3_FAILURE_ADDRESS "vsock://fixture.invalid/fail"
#define FIXTURE_DEFAULT_CONNECT_TIMEOUT_MS 0U

static dcgmReturn_t fixtureInitStatus = DCGM_ST_OK;
static dcgmReturn_t fixtureEmbeddedStartStatus = DCGM_ST_OK;
static dcgmReturn_t fixtureEmbeddedOptionsStatus = DCGM_ST_OK;
static int fixtureInitialized;
static int fixtureEmbedded;
static dcgmHandle_t fixtureEmbeddedHandle;
static int fixtureConnected;
static int fixtureGroupCreated;
static char fixtureCalls[128];
static size_t fixtureCallCount;

/* fixtureRecord appends a native call to the log checked by the Go tests. */
static void fixtureRecord(char call)
{
    if (fixtureCallCount + 1 >= sizeof(fixtureCalls)) {
        return;
    }

    fixtureCalls[fixtureCallCount++] = call;
    fixtureCalls[fixtureCallCount] = '\0';
}

/* dcgmNativeFixtureReset clears session, group, and call state between cases. */
void dcgmNativeFixtureReset(void)
{
    fixtureInitStatus = DCGM_ST_OK;
    fixtureEmbeddedStartStatus = DCGM_ST_OK;
    fixtureEmbeddedOptionsStatus = DCGM_ST_OK;
    fixtureInitialized = 0;
    fixtureEmbedded = 0;
    fixtureEmbeddedHandle = 0;
    fixtureConnected = 0;
    fixtureGroupCreated = 0;
    fixtureCallCount = 0;
    fixtureCalls[0] = '\0';
}

/* dcgmNativeFixtureSetInitStatus sets the status returned by native initialization. */
void dcgmNativeFixtureSetInitStatus(int status)
{
    fixtureInitStatus = (dcgmReturn_t)status;
}

void dcgmNativeFixtureSetEmbeddedStartStatus(int status)
{
    fixtureEmbeddedStartStatus = (dcgmReturn_t)status;
}

void dcgmNativeFixtureSetEmbeddedOptionsStatus(int status)
{
    fixtureEmbeddedOptionsStatus = (dcgmReturn_t)status;
}

int dcgmNativeFixtureIsInitialized(void)
{
    return fixtureInitialized;
}

/* dcgmNativeFixtureCallLog returns the recorded call sequence. */
const char *dcgmNativeFixtureCallLog(void)
{
    return fixtureCalls;
}

/* dcgmInit records initialization and returns the configured result. */
dcgmReturn_t dcgmInit(void)
{
    fixtureRecord('I');
    if (fixtureInitStatus != DCGM_ST_OK) {
        return fixtureInitStatus;
    }
    if (fixtureInitialized) {
        return DCGM_ST_BADPARAM;
    }

    fixtureInitialized = 1;
    return DCGM_ST_OK;
}

/* dcgmShutdown clears initialization after the active connection or embedded session stops. */
dcgmReturn_t dcgmShutdown(void)
{
    fixtureRecord('S');
    if (!fixtureInitialized || fixtureConnected || fixtureEmbedded) {
        return DCGM_ST_BADPARAM;
    }

    fixtureInitialized = 0;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmStartEmbedded(dcgmOperationMode_t mode, dcgmHandle_t *handle)
{
    fixtureRecord('E');
    if (!fixtureInitialized || fixtureConnected || fixtureEmbedded ||
        mode != DCGM_OPERATION_MODE_AUTO || handle == NULL) {
        return DCGM_ST_BADPARAM;
    }
    if (fixtureEmbeddedStartStatus != DCGM_ST_OK) {
        return fixtureEmbeddedStartStatus;
    }

    fixtureEmbedded = 1;
    fixtureEmbeddedHandle = FIXTURE_HANDLE;
    *handle = FIXTURE_HANDLE;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmStartEmbedded_v2(dcgmStartEmbeddedV2Params_v1 *params)
{
    fixtureRecord('V');
    if (!fixtureInitialized || fixtureConnected || fixtureEmbedded || params == NULL) {
        return DCGM_ST_BADPARAM;
    }
    dcgmStartEmbeddedV2Params_v3 *current = (dcgmStartEmbeddedV2Params_v3 *)params;
    if (current->version != dcgmStartEmbeddedV2Params_version3 || current->opMode != DCGM_OPERATION_MODE_AUTO ||
        current->logFile == NULL || strcmp(current->logFile, "/tmp/native-session.log") != 0 ||
        current->severity != DcgmLoggingSeverityWarning || current->denyListCount != 2 ||
        current->denyList[0] != DcgmModuleIdHealth || current->denyList[1] != DcgmModuleIdDiag) {
        return DCGM_ST_BADPARAM;
    }
    if (fixtureEmbeddedOptionsStatus != DCGM_ST_OK) {
        return fixtureEmbeddedOptionsStatus;
    }

    fixtureEmbedded = 1;
    fixtureEmbeddedHandle = FIXTURE_EMBEDDED_OPTIONS_HANDLE;
    current->dcgmHandle = FIXTURE_EMBEDDED_OPTIONS_HANDLE;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmStopEmbedded(dcgmHandle_t handle)
{
    fixtureRecord('T');
    if (!fixtureInitialized || !fixtureEmbedded || handle != fixtureEmbeddedHandle) {
        return DCGM_ST_BADPARAM;
    }

    fixtureEmbedded = 0;
    fixtureEmbeddedHandle = 0;
    return DCGM_ST_OK;
}

/* dcgmConnect_v2 checks the V2 connection request and publishes a fixture handle on success. */
dcgmReturn_t dcgmConnect_v2(const char *address,
                            dcgmConnectV2Params_t *connectParams,
                            dcgmHandle_t *dcgmHandle)
{
    fixtureRecord('2');
    if (!fixtureInitialized || address == NULL || connectParams == NULL || dcgmHandle == NULL ||
        connectParams->version != dcgmConnectV2Params_version2 || connectParams->persistAfterDisconnect != 0 ||
        connectParams->timeoutMs != FIXTURE_DEFAULT_CONNECT_TIMEOUT_MS || connectParams->addressIsUnixSocket != 1) {
        return DCGM_ST_BADPARAM;
    }

    if (strcmp(address, FIXTURE_V2_FAILURE_ADDRESS) == 0) {
        return DCGM_ST_GENERIC_ERROR;
    }
    if (strcmp(address, FIXTURE_V2_ADDRESS) != 0) {
        return DCGM_ST_BADPARAM;
    }

    fixtureConnected = 1;
    *dcgmHandle = FIXTURE_HANDLE;
    return DCGM_ST_OK;
}

/* dcgmConnect_v3 checks the V3 connection string and publishes the fixture handle on success. */
dcgmReturn_t dcgmConnect_v3(const char *connectionString,
                            dcgmConnectV3Params_t *connectParams,
                            dcgmHandle_t *dcgmHandle)
{
    fixtureRecord('3');
    if (!fixtureInitialized || connectionString == NULL || connectParams == NULL || dcgmHandle == NULL ||
        connectParams->version != dcgmConnectV3Params_version1 || connectParams->persistAfterDisconnect != 0 ||
        connectParams->timeoutMs != FIXTURE_DEFAULT_CONNECT_TIMEOUT_MS) {
        return DCGM_ST_BADPARAM;
    }

    if (strcmp(connectionString, FIXTURE_V3_FAILURE_ADDRESS) == 0) {
        return DCGM_ST_GENERIC_ERROR;
    }
    if (strcmp(connectionString, FIXTURE_V3_ADDRESS) != 0) {
        return DCGM_ST_BADPARAM;
    }

    fixtureConnected = 1;
    *dcgmHandle = FIXTURE_HANDLE;
    return DCGM_ST_OK;
}

/* dcgmDisconnect ends the active fixture connection. */
dcgmReturn_t dcgmDisconnect(dcgmHandle_t dcgmHandle)
{
    fixtureRecord('D');
    if (!fixtureInitialized || !fixtureConnected || dcgmHandle != FIXTURE_HANDLE) {
        return DCGM_ST_BADPARAM;
    }

    fixtureConnected = 0;
    return DCGM_ST_OK;
}

/* dcgmGroupCreate creates the fixture group or returns the expected rejection. */
dcgmReturn_t dcgmGroupCreate(dcgmHandle_t dcgmHandle,
                             dcgmGroupType_t groupType,
                             const char *groupName,
                             dcgmGpuGrp_t *groupId)
{
    fixtureRecord('C');
    if (!fixtureConnected || dcgmHandle != FIXTURE_HANDLE || groupType != DCGM_GROUP_EMPTY || groupName == NULL ||
        groupId == NULL) {
        return DCGM_ST_BADPARAM;
    }
    if (strcmp(groupName, "fixture-create-rejected") == 0) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    if (strcmp(groupName, "fixture mixed group") != 0 || fixtureGroupCreated) {
        return DCGM_ST_BADPARAM;
    }

    fixtureGroupCreated = 1;
    *groupId = FIXTURE_SUCCESS_GROUP;
    return DCGM_ST_OK;
}

/* dcgmGroupAddDevice records the device request and rejects the configured failure case. */
dcgmReturn_t dcgmGroupAddDevice(dcgmHandle_t dcgmHandle, dcgmGpuGrp_t groupId, unsigned int gpuId)
{
    fixtureRecord('A');
    if (!fixtureConnected || !fixtureGroupCreated || dcgmHandle != FIXTURE_HANDLE || groupId != FIXTURE_SUCCESS_GROUP) {
        return DCGM_ST_BADPARAM;
    }
    if (gpuId == 99) {
        return DCGM_ST_GENERIC_ERROR;
    }
    return gpuId == 9 ? DCGM_ST_OK : DCGM_ST_BADPARAM;
}

/* dcgmGroupRemoveDevice validates the removal request for the fixture group. */
dcgmReturn_t dcgmGroupRemoveDevice(dcgmHandle_t dcgmHandle, dcgmGpuGrp_t groupId, unsigned int gpuId)
{
    fixtureRecord('R');
    if (!fixtureConnected || !fixtureGroupCreated || dcgmHandle != FIXTURE_HANDLE || groupId != FIXTURE_SUCCESS_GROUP ||
        gpuId != 9) {
        return DCGM_ST_BADPARAM;
    }

    return DCGM_ST_OK;
}

/* dcgmGroupDestroy clears the fixture group. */
dcgmReturn_t dcgmGroupDestroy(dcgmHandle_t dcgmHandle, dcgmGpuGrp_t groupId)
{
    fixtureRecord('X');
    if (!fixtureConnected || !fixtureGroupCreated || dcgmHandle != FIXTURE_HANDLE || groupId != FIXTURE_SUCCESS_GROUP) {
        return DCGM_ST_BADPARAM;
    }

    fixtureGroupCreated = 0;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGroupGetInfo(dcgmHandle_t dcgmHandle,
                              dcgmGpuGrp_t groupId,
                              dcgmGroupInfo_t *groupInfo)
{
    fixtureRecord('G');
    if (dcgmHandle != FIXTURE_HANDLE || groupInfo == NULL || groupInfo->version != dcgmGroupInfo_version3) {
        return DCGM_ST_BADPARAM;
    }

    if (groupId == FIXTURE_REJECTED_GROUP) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    if (groupId != FIXTURE_SUCCESS_GROUP) {
        return DCGM_ST_BADPARAM;
    }

    memset(groupInfo, 0, sizeof(*groupInfo));
    groupInfo->version = dcgmGroupInfo_version3;
    groupInfo->count = 3;
    strcpy(groupInfo->groupName, "fixture mixed group");
    groupInfo->entityList[0].entityGroupId = DCGM_FE_GPU;
    groupInfo->entityList[0].entityId = 2;
    groupInfo->entityList[1].entityGroupId = DCGM_FE_GPU;
    groupInfo->entityList[1].entityId = 9;
    groupInfo->entityList[2].entityGroupId = DCGM_FE_SWITCH;
    groupInfo->entityList[2].entityId = 4;
    return DCGM_ST_OK;
}

const char *errorString(dcgmReturn_t status)
{
    if (status == DCGM_ST_INIT_ERROR) {
        return "fixture native init failed";
    }

    if (status == DCGM_ST_GENERIC_ERROR) {
        return "fixture native operation failed";
    }

    if (status == DCGM_ST_NOT_CONFIGURED) {
        return "fixture group not found";
    }

    if (status == DCGM_ST_BADPARAM) {
        return "fixture request mismatch";
    }

    return "fixture unexpected status";
}

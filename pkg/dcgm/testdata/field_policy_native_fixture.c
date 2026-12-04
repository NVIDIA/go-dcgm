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
#include "field_policy_native_fixture.h"

#include <dlfcn.h>
#include <string.h>

#define FIELD_POLICY_FIXTURE_HANDLE ((dcgmHandle_t)0x12345678)
#define FIELD_POLICY_FIXTURE_ID UINT64_C(0x123456789abcdef0)
#define FIELD_POLICY_FIXTURE_CREATED_ID UINT64_C(0x0fedcba987654321)
#define FIELD_POLICY_FIXTURE_SECOND_ID UINT64_C(0x200000002)

static fieldPolicyNativeFixtureState_t fixtureState;
static fpRecvPolicyViolation registeredCallback;
static uint64_t registeredUserData;

static void copyText(char *destination, const char *source, size_t capacity)
{
    if (capacity == 0) {
        return;
    }

    size_t length = strlen(source);
    if (length >= capacity) {
        length = capacity - 1;
    }

    memcpy(destination, source, length);
    destination[length] = '\0';
}

void fieldPolicyNativeFixtureReset(void)
{
    memset(&fixtureState, 0, sizeof(fixtureState));
    fixtureState.listMode = FIELD_POLICY_FIXTURE_LIST_STABLE;
    fixtureState.deleteStatus = DCGM_ST_OK;
    fixtureState.enableStatus = DCGM_ST_OK;
    fixtureState.disableStatus = DCGM_ST_OK;
    fixtureState.deliverDuringUnregister = 0;
    fixtureState.unregisterCallbackResult = -1;
    registeredCallback = NULL;
    registeredUserData = 0;
}

void fieldPolicyNativeFixtureSetListMode(int mode)
{
    fixtureState.listMode = mode;
}

void fieldPolicyNativeFixtureSetOperationStatuses(dcgmReturn_t deleteStatus, dcgmReturn_t enableStatus, dcgmReturn_t disableStatus)
{
    fixtureState.deleteStatus = deleteStatus;
    fixtureState.enableStatus = enableStatus;
    fixtureState.disableStatus = disableStatus;
}

void fieldPolicyNativeFixtureSetDeliverDuringUnregister(int enabled)
{
    fixtureState.deliverDuringUnregister = enabled;
}

unsigned int fieldPolicyNativeFixtureExpectedInfoVersion(void)
{
    return dcgmPolicyInfo_version;
}

const fieldPolicyNativeFixtureState_t *fieldPolicyNativeFixtureGetState(void)
{
    return &fixtureState;
}

void *fieldPolicyNativeFixtureOpenNoPolicyLibrary(void)
{
    return dlopen("libm.so.6", RTLD_NOW | RTLD_LOCAL);
}

int fieldPolicyNativeFixtureCloseLibrary(void *library)
{
    return dlclose(library);
}

static void fillReadbackPolicy(dcgmPolicyInfo_t *policy, int index)
{
    memset(policy, 0, sizeof(*policy));
    policy->version = dcgmPolicyInfo_version;
    if (index == 0) {
        policy->policyId = FIELD_POLICY_FIXTURE_ID;
        policy->fieldId = DCGM_FI_DEV_GPU_TEMP;
        copyText(policy->name, "native-temperature", sizeof(policy->name));
        policy->currentValue = 81.5;
        policy->threshold = 80.0;
        policy->policyOperator = DCGM_POLICY_OP_GT;
        policy->entities[0].entityGroupId = DCGM_FE_GPU;
        policy->entities[0].entityId = 3;
        policy->entities[1].entityGroupId = DCGM_FE_SWITCH;
        policy->entities[1].entityId = 2;
        policy->entityCount = 2;
        policy->channelMask = DCGM_POLICY_CHANNEL_CONSOLE | DCGM_POLICY_CHANNEL_CALLBACK;
        policy->state = DCGM_POLICY_STATE_ENABLED;
        policy->rateLimitSec = 7;
        policy->createdAt = 1700000000123456LL;
        policy->violationCount = 9;
        policy->lastTriggeredTimestamp = 1700000001123456LL;
        return;
    }

    policy->policyId = FIELD_POLICY_FIXTURE_SECOND_ID;
    policy->fieldId = DCGM_FI_DEV_POWER_USAGE;
    copyText(policy->name, "native-power", sizeof(policy->name));
    policy->currentValue = 513.5;
    policy->threshold = 500.0;
    policy->policyOperator = DCGM_POLICY_OP_GE;
    policy->entities[0].entityGroupId = DCGM_FE_GPU;
    policy->entities[0].entityId = 4;
    policy->entityCount = 1;
    policy->channelMask = DCGM_POLICY_CHANNEL_FILE;
    policy->state = DCGM_POLICY_STATE_DISABLED;
    policy->rateLimitSec = 3;
}

static void fillViolation(dcgm_policy_violation_t *violation, int callbackEvent)
{
    memset(violation, 0, sizeof(*violation));
    if (callbackEvent) {
        violation->policyId = FIELD_POLICY_FIXTURE_SECOND_ID;
        copyText(violation->policyName, "callback-power", sizeof(violation->policyName));
        copyText(violation->fieldName, "GPU power usage", sizeof(violation->fieldName));
        violation->fieldId = DCGM_FI_DEV_POWER_USAGE;
        violation->entity.entityGroupId = DCGM_FE_GPU;
        violation->entity.entityId = 6;
        violation->currentValue = 621.25;
        violation->thresholdValue = 600.5;
        violation->policyOperator = DCGM_POLICY_OP_GT;
        violation->channelMask = DCGM_POLICY_CHANNEL_CALLBACK;
        violation->timestamp = 1700000004123456LL;
        return;
    }

    violation->policyId = FIELD_POLICY_FIXTURE_ID;
    copyText(violation->policyName, "native-temperature", sizeof(violation->policyName));
    copyText(violation->fieldName, "GPU temperature", sizeof(violation->fieldName));
    violation->fieldId = DCGM_FI_DEV_GPU_TEMP;
    violation->entity.entityGroupId = DCGM_FE_GPU;
    violation->entity.entityId = 3;
    violation->currentValue = 90.25;
    violation->thresholdValue = 88.5;
    violation->policyOperator = DCGM_POLICY_OP_GE;
    violation->channelMask = DCGM_POLICY_CHANNEL_CONSOLE | DCGM_POLICY_CHANNEL_CALLBACK;
    violation->timestamp = 1700000000123456LL;
}

dcgmReturn_t dcgmPolicyCreate(dcgmHandle_t handle,
                              unsigned short fieldId,
                              const char *name,
                              double threshold,
                              dcgmPolicyOperator_t policyOperator,
                              const dcgmGroupEntityPair_t *entities,
                              unsigned int entityCount,
                              unsigned int channelMask,
                              unsigned int enabled,
                              unsigned int rateLimitSec,
                              uint64_t *policyId)
{
    ++fixtureState.createCalls;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE || name == NULL || policyId == NULL || entityCount > 2 ||
        (entityCount > 0 && entities == NULL)) {
        return DCGM_ST_BADPARAM;
    }

    memset(&fixtureState.lastCreateRequest, 0, sizeof(fixtureState.lastCreateRequest));
    fixtureState.lastCreateRequest.fieldId = fieldId;
    copyText(fixtureState.lastCreateRequest.name, name, sizeof(fixtureState.lastCreateRequest.name));
    fixtureState.lastCreateRequest.threshold = threshold;
    fixtureState.lastCreateRequest.policyOperator = policyOperator;
    for (unsigned int i = 0; i < entityCount; ++i) {
        fixtureState.lastCreateRequest.entities[i] = entities[i];
    }
    fixtureState.lastCreateRequest.entityCount = entityCount;
    fixtureState.lastCreateRequest.channelMask = channelMask;
    fixtureState.lastCreateRequest.enabled = enabled;
    fixtureState.lastCreateRequest.rateLimitSec = rateLimitSec;
    fixtureState.lastCreateRequest.entitiesNull = entities == NULL;
    *policyId = FIELD_POLICY_FIXTURE_CREATED_ID;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmPolicyModify(dcgmHandle_t handle, const dcgmPolicyInfo_t *policy)
{
    ++fixtureState.modifyCalls;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE || policy == NULL || policy->version != dcgmPolicyInfo_version) {
        return DCGM_ST_BADPARAM;
    }

    memcpy(&fixtureState.lastModifiedPolicy, policy, sizeof(fixtureState.lastModifiedPolicy));
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmPolicyDelete(dcgmHandle_t handle, unsigned short fieldId, uint64_t policyId, unsigned int deleteAll)
{
    ++fixtureState.deleteCalls;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE) {
        return DCGM_ST_BADPARAM;
    }

    fixtureState.lastDeleteFieldID = fieldId;
    fixtureState.lastDeletePolicyID = policyId;
    fixtureState.lastDeleteAll = deleteAll;
    return fixtureState.deleteStatus;
}

dcgmReturn_t dcgmPolicyEnable(dcgmHandle_t handle, unsigned short fieldId, uint64_t policyId)
{
    ++fixtureState.enableCalls;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE) {
        return DCGM_ST_BADPARAM;
    }

    fixtureState.lastEnableFieldID = fieldId;
    fixtureState.lastEnablePolicyID = policyId;
    return fixtureState.enableStatus;
}

dcgmReturn_t dcgmPolicyDisable(dcgmHandle_t handle, unsigned short fieldId, uint64_t policyId)
{
    ++fixtureState.disableCalls;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE) {
        return DCGM_ST_BADPARAM;
    }

    fixtureState.lastDisableFieldID = fieldId;
    fixtureState.lastDisablePolicyID = policyId;
    return fixtureState.disableStatus;
}

dcgmReturn_t dcgmPolicyGetOne(dcgmHandle_t handle, unsigned short fieldId, uint64_t policyId, dcgmPolicyInfo_t *policy)
{
    ++fixtureState.getOneCalls;
    fixtureState.lastGetOneFieldID = fieldId;
    fixtureState.lastGetOnePolicyID = policyId;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE || fieldId != DCGM_FI_DEV_GPU_TEMP ||
        policyId != FIELD_POLICY_FIXTURE_ID || policy == NULL || policy->version != dcgmPolicyInfo_version) {
        return DCGM_ST_BADPARAM;
    }

    fillReadbackPolicy(policy, 0);
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmPolicyGetAll(dcgmHandle_t handle, dcgmPolicyInfo_t *policies, unsigned int *count)
{
    ++fixtureState.getAllCalls;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE || count == NULL) {
        return DCGM_ST_BADPARAM;
    }

    if (policies == NULL) {
        *count = fixtureState.listMode == FIELD_POLICY_FIXTURE_LIST_GROWS ? 1 : 2;
        return DCGM_ST_INSUFFICIENT_SIZE;
    }

    fixtureState.lastGetAllCapacity = *count;
    if (fixtureState.listMode == FIELD_POLICY_FIXTURE_LIST_GROWS || *count < 2) {
        *count = 2;
        return DCGM_ST_INSUFFICIENT_SIZE;
    }
    for (unsigned int i = 0; i < 2; ++i) {
        if (policies[i].version != dcgmPolicyInfo_version) {
            return DCGM_ST_BADPARAM;
        }
        fillReadbackPolicy(&policies[i], (int)i);
    }

    *count = 2;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmPolicyGetViolations(dcgmHandle_t handle,
                                     int64_t sinceTimestamp,
                                     dcgm_policy_violation_t *violations,
                                     unsigned int *count)
{
    ++fixtureState.violationCalls;
    fixtureState.lastViolationSince = sinceTimestamp;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE || violations == NULL || count == NULL || *count < 1) {
        return DCGM_ST_BADPARAM;
    }

    fixtureState.lastViolationCapacity = *count;
    fillViolation(&violations[0], 0);
    *count = 1;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmPolicyRegister_v3(dcgmHandle_t handle,
                                   unsigned short fieldId,
                                   uint64_t policyId,
                                   fpRecvPolicyViolation callback,
                                   uint64_t userData)
{
    ++fixtureState.registerCalls;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE || callback == NULL || registeredCallback != NULL) {
        return DCGM_ST_BADPARAM;
    }

    fixtureState.lastRegisterFieldID = fieldId;
    fixtureState.lastRegisterPolicyID = policyId;
    fixtureState.lastRegisterUserData = userData;
    registeredCallback = callback;
    registeredUserData = userData;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmPolicyUnregister_v3(dcgmHandle_t handle, unsigned short fieldId, uint64_t policyId)
{
    ++fixtureState.unregisterCalls;
    if (handle != FIELD_POLICY_FIXTURE_HANDLE || registeredCallback == NULL ||
        fieldId != fixtureState.lastRegisterFieldID || policyId != fixtureState.lastRegisterPolicyID) {
        return DCGM_ST_BADPARAM;
    }

    fixtureState.lastUnregisterFieldID = fieldId;
    fixtureState.lastUnregisterPolicyID = policyId;
    if (fixtureState.deliverDuringUnregister) {
        dcgm_policy_violation_t violation;
        fillViolation(&violation, 1);
        fixtureState.unregisterCallbackResult = registeredCallback(&violation, registeredUserData);
    }
    registeredCallback = NULL;
    registeredUserData = 0;
    return DCGM_ST_OK;
}

int fieldPolicyNativeFixtureDeliverCallback(void)
{
    return fieldPolicyNativeFixtureDeliverCallbackWithUserData(registeredUserData);
}

int fieldPolicyNativeFixtureDeliverCallbackWithUserData(uint64_t userData)
{
    if (registeredCallback == NULL) {
        return -1;
    }

    dcgm_policy_violation_t violation;
    fillViolation(&violation, 1);
    return registeredCallback(&violation, userData);
}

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
#include "policy_native_fixture.h"

#include <string.h>

#define POLICY_FIXTURE_HANDLE ((dcgmHandle_t)0x12345678)
#define POLICY_FIXTURE_GROUP ((dcgmGpuGrp_t)37)
#define POLICY_FIXTURE_REJECTED_GROUP ((dcgmGpuGrp_t)51)

static int readMode;
static unsigned int setCalls;
static unsigned int getCalls;
static unsigned int registerCalls;
static unsigned int unregisterCalls;
static int lastGetCount;
static dcgmPolicy_t lastSetPolicy;
static uint32_t lastRegistrationCondition;
static uint64_t lastRegistrationData;
static uint32_t lastUnregistrationCondition;
static uint64_t lastUnregistrationGroup;
static fpRecvUpdates registeredCallback;
static uint64_t registeredUserData;
static int callOrder[8];
static unsigned int callOrderCount;

static void recordCall(int call)
{
    if (callOrderCount < sizeof(callOrder) / sizeof(callOrder[0])) {
        callOrder[callOrderCount++] = call;
    }
}

void policyNativeFixtureReset(void)
{
    readMode = POLICY_FIXTURE_READ_ALL;
    setCalls = 0;
    getCalls = 0;
    registerCalls = 0;
    unregisterCalls = 0;
    lastGetCount = 0;
    memset(&lastSetPolicy, 0, sizeof(lastSetPolicy));
    lastRegistrationCondition = 0;
    lastRegistrationData = 0;
    lastUnregistrationCondition = 0;
    lastUnregistrationGroup = 0;
    registeredCallback = NULL;
    registeredUserData = 0;
    memset(callOrder, 0, sizeof(callOrder));
    callOrderCount = 0;
}

void policyNativeFixtureSetReadMode(int mode)
{
    readMode = mode;
}

uint32_t policyNativeFixtureExpectedVersion(void)
{
    return dcgmPolicy_version;
}

unsigned int policyNativeFixtureSetCalls(void)
{
    return __atomic_load_n(&setCalls, __ATOMIC_ACQUIRE);
}

unsigned int policyNativeFixtureGetCalls(void)
{
    return __atomic_load_n(&getCalls, __ATOMIC_ACQUIRE);
}

unsigned int policyNativeFixtureRegisterCalls(void)
{
    return __atomic_load_n(&registerCalls, __ATOMIC_ACQUIRE);
}

unsigned int policyNativeFixtureUnregisterCalls(void)
{
    return __atomic_load_n(&unregisterCalls, __ATOMIC_ACQUIRE);
}

int policyNativeFixtureLastGetCount(void)
{
    return lastGetCount;
}

uint32_t policyNativeFixtureLastSetVersion(void)
{
    return lastSetPolicy.version;
}

uint32_t policyNativeFixtureLastSetMode(void)
{
    return (uint32_t)lastSetPolicy.mode;
}

uint32_t policyNativeFixtureLastSetIsolation(void)
{
    return (uint32_t)lastSetPolicy.isolation;
}

uint32_t policyNativeFixtureLastSetAction(void)
{
    return (uint32_t)lastSetPolicy.action;
}

uint32_t policyNativeFixtureLastSetValidation(void)
{
    return (uint32_t)lastSetPolicy.validation;
}

uint32_t policyNativeFixtureLastSetCondition(void)
{
    return (uint32_t)lastSetPolicy.condition;
}

uint32_t policyNativeFixtureLastSetParameterTag(unsigned int index)
{
    if (index >= DCGM_POLICY_COND_MAX) {
        return UINT32_MAX;
    }

    return (uint32_t)lastSetPolicy.parms[index].tag;
}

uint64_t policyNativeFixtureLastSetParameterLong(unsigned int index)
{
    if (index >= DCGM_POLICY_COND_MAX) {
        return UINT64_MAX;
    }

    return lastSetPolicy.parms[index].val.llval;
}

uint32_t policyNativeFixtureLastSetParameterBool(unsigned int index)
{
    if (index >= DCGM_POLICY_COND_MAX) {
        return UINT32_MAX;
    }

    return lastSetPolicy.parms[index].val.boolean;
}

uint32_t policyNativeFixtureLastRegistrationCondition(void)
{
    return lastRegistrationCondition;
}

uint64_t policyNativeFixtureLastRegistrationData(void)
{
    return lastRegistrationData;
}

uint32_t policyNativeFixtureLastUnregistrationCondition(void)
{
    return lastUnregistrationCondition;
}

uint64_t policyNativeFixtureLastUnregistrationGroup(void)
{
    return lastUnregistrationGroup;
}

unsigned int policyNativeFixtureCallOrderCount(void)
{
    return callOrderCount;
}

int policyNativeFixtureCallOrderAt(unsigned int index)
{
    if (index >= callOrderCount) {
        return -1;
    }

    return callOrder[index];
}

static void fillPolicy(dcgmPolicy_t *policy, int includeXid, unsigned int thermalThreshold)
{
    memset(policy, 0, sizeof(*policy));
    policy->version = dcgmPolicy_version;
    policy->mode = DCGM_OPERATION_MODE_AUTO;
    policy->isolation = DCGM_POLICY_ISOLATION_NONE;
    policy->action = DCGM_POLICY_ACTION_GPURESET;
    policy->validation = DCGM_POLICY_VALID_SV_SHORT;
    policy->condition = DCGM_POLICY_COND_THERMAL;
    policy->parms[DCGM_POLICY_COND_IDX_THERMAL].tag = LLONG;
    policy->parms[DCGM_POLICY_COND_IDX_THERMAL].val.llval = thermalThreshold;
    if (includeXid) {
        policy->condition |= DCGM_POLICY_COND_XID;
        policy->parms[DCGM_POLICY_COND_IDX_XID].tag = BOOL;
        policy->parms[DCGM_POLICY_COND_IDX_XID].val.boolean = 1;
    }
}

dcgmReturn_t dcgmPolicySet(dcgmHandle_t handle,
                           dcgmGpuGrp_t group,
                           dcgmPolicy_t *policy,
                           dcgmStatus_t statusHandle)
{
    (void)statusHandle;
    __atomic_add_fetch(&setCalls, 1, __ATOMIC_RELEASE);
    recordCall(POLICY_FIXTURE_CALL_SET);
    if (handle != POLICY_FIXTURE_HANDLE || policy == NULL) {
        return DCGM_ST_BADPARAM;
    }
    if (group != POLICY_FIXTURE_GROUP && group != POLICY_FIXTURE_REJECTED_GROUP) {
        return DCGM_ST_BADPARAM;
    }

    memcpy(&lastSetPolicy, policy, sizeof(lastSetPolicy));
    if (policy->version != dcgmPolicy_version) {
        return DCGM_ST_VER_MISMATCH;
    }
    if (group == POLICY_FIXTURE_REJECTED_GROUP) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    return DCGM_ST_OK;
}

dcgmReturn_t dcgmPolicyGet(dcgmHandle_t handle,
                           dcgmGpuGrp_t group,
                           int count,
                           dcgmPolicy_t *policies,
                           dcgmStatus_t statusHandle)
{
    (void)statusHandle;
    __atomic_add_fetch(&getCalls, 1, __ATOMIC_RELEASE);
    recordCall(POLICY_FIXTURE_CALL_GET);
    lastGetCount = count;
    if (handle != POLICY_FIXTURE_HANDLE || group != POLICY_FIXTURE_GROUP || count != 2 || policies == NULL) {
        return DCGM_ST_BADPARAM;
    }
    for (int i = 0; i < count; ++i) {
        if (policies[i].version != dcgmPolicy_version) {
            return DCGM_ST_VER_MISMATCH;
        }
    }
    if (readMode == POLICY_FIXTURE_READ_MISSING) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    if (readMode == POLICY_FIXTURE_READ_FAILURE) {
        return DCGM_ST_BADPARAM;
    }

    memset(policies, 0, sizeof(*policies) * (size_t)count);
    if (readMode == POLICY_FIXTURE_READ_THERMAL_ONLY) {
        fillPolicy(&policies[0], 0, 86);
        fillPolicy(&policies[1], 0, 87);
        return DCGM_ST_OK;
    }

    fillPolicy(&policies[0], 1, 86);
    fillPolicy(&policies[1], 1, 87);
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmPolicyRegister_v2(dcgmHandle_t handle,
                                  dcgmGpuGrp_t group,
                                  dcgmPolicyCondition_t condition,
                                  fpRecvUpdates callback,
                                  uint64_t userData)
{
    __atomic_add_fetch(&registerCalls, 1, __ATOMIC_RELEASE);
    recordCall(POLICY_FIXTURE_CALL_REGISTER);
    if (handle != POLICY_FIXTURE_HANDLE || group != POLICY_FIXTURE_GROUP || callback == NULL) {
        return DCGM_ST_BADPARAM;
    }

    lastRegistrationCondition = (uint32_t)condition;
    lastRegistrationData = userData;
    registeredCallback = callback;
    registeredUserData = userData;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmPolicyUnregister(dcgmHandle_t handle,
                                  dcgmGpuGrp_t group,
                                  dcgmPolicyCondition_t condition)
{
    lastUnregistrationCondition = (uint32_t)condition;
    lastUnregistrationGroup = (uint64_t)group;
    if (handle != POLICY_FIXTURE_HANDLE || group != POLICY_FIXTURE_GROUP ||
        registeredCallback == NULL || condition != (dcgmPolicyCondition_t)lastRegistrationCondition) {
        __atomic_add_fetch(&unregisterCalls, 1, __ATOMIC_RELEASE);
        return DCGM_ST_BADPARAM;
    }

    registeredCallback = NULL;
    registeredUserData = 0;
    __atomic_add_fetch(&unregisterCalls, 1, __ATOMIC_RELEASE);
    return DCGM_ST_OK;
}

int policyNativeFixtureDeliverXidForUserData(uint64_t userData)
{
    if (registeredCallback == NULL) {
        return -1;
    }

    dcgmPolicyCallbackResponse_t response;
    memset(&response, 0, sizeof(response));
    response.version = dcgmPolicyCallbackResponse_version;
    response.condition = DCGM_POLICY_COND_XID;
    response.val.xid.timestamp = 1700000000LL * 1000000LL;
    response.val.xid.errnum = 79;
    response.gpuId = 9;
    return registeredCallback(&response, userData);
}

int policyNativeFixtureDeliverXid(void)
{
    return policyNativeFixtureDeliverXidForUserData(registeredUserData);
}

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

#ifndef GO_DCGM_FIELD_POLICY_NATIVE_FIXTURE_H
#define GO_DCGM_FIELD_POLICY_NATIVE_FIXTURE_H

#include "dcgm_agent.h"

enum
{
    FIELD_POLICY_FIXTURE_LIST_STABLE = 0,
    FIELD_POLICY_FIXTURE_LIST_GROWS = 1,
};

typedef struct fieldPolicyNativeCreateRequest
{
    unsigned short fieldId;
    char name[DCGM_MAX_STR_LENGTH];
    double threshold;
    dcgmPolicyOperator_t policyOperator;
    dcgmGroupEntityPair_t entities[2];
    unsigned int entityCount;
    unsigned int channelMask;
    unsigned int enabled;
    unsigned int rateLimitSec;
    int entitiesNull;
} fieldPolicyNativeCreateRequest_t;

typedef struct fieldPolicyNativeFixtureState
{
    int listMode;
    unsigned int createCalls;
    unsigned int modifyCalls;
    unsigned int deleteCalls;
    unsigned int enableCalls;
    unsigned int disableCalls;
    unsigned int getOneCalls;
    unsigned int getAllCalls;
    unsigned int violationCalls;
    unsigned int registerCalls;
    unsigned int unregisterCalls;
    fieldPolicyNativeCreateRequest_t lastCreateRequest;
    dcgmPolicyInfo_t lastModifiedPolicy;
    unsigned short lastGetOneFieldID;
    uint64_t lastGetOnePolicyID;
    unsigned int lastGetAllCapacity;
    int64_t lastViolationSince;
    unsigned int lastViolationCapacity;
    unsigned short lastEnableFieldID;
    uint64_t lastEnablePolicyID;
    unsigned short lastDisableFieldID;
    uint64_t lastDisablePolicyID;
    unsigned short lastDeleteFieldID;
    uint64_t lastDeletePolicyID;
    unsigned int lastDeleteAll;
    unsigned short lastRegisterFieldID;
    uint64_t lastRegisterPolicyID;
    uint64_t lastRegisterUserData;
    unsigned short lastUnregisterFieldID;
    uint64_t lastUnregisterPolicyID;
    dcgmReturn_t deleteStatus;
    dcgmReturn_t enableStatus;
    dcgmReturn_t disableStatus;
    int deliverDuringUnregister;
    int unregisterCallbackResult;
} fieldPolicyNativeFixtureState_t;

void fieldPolicyNativeFixtureReset(void);
void fieldPolicyNativeFixtureSetListMode(int mode);
void fieldPolicyNativeFixtureSetOperationStatuses(dcgmReturn_t deleteStatus, dcgmReturn_t enableStatus, dcgmReturn_t disableStatus);
void fieldPolicyNativeFixtureSetDeliverDuringUnregister(int enabled);
unsigned int fieldPolicyNativeFixtureExpectedInfoVersion(void);
const fieldPolicyNativeFixtureState_t *fieldPolicyNativeFixtureGetState(void);
int fieldPolicyNativeFixtureDeliverCallback(void);
int fieldPolicyNativeFixtureDeliverCallbackWithUserData(uint64_t userData);
void *fieldPolicyNativeFixtureOpenNoPolicyLibrary(void);
int fieldPolicyNativeFixtureCloseLibrary(void *library);

#endif

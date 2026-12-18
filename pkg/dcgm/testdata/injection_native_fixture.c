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

/*
 * Stand-ins for the DCGM test APIs that create fake entities, inject field
 * values and set NvLink link states. Each call records its request and
 * returns the status the Go test selected. A request with the wrong handle
 * or version returns DCGM_ST_BADPARAM, which the tests never select.
 */

#include "injection_native_fixture.h"
#include <string.h>

static dcgmReturn_t fixtureResult = DCGM_ST_OK;
static int fixtureCountOverridden;
static unsigned int fixtureReturnedCount;
static char fixtureCalls[64];
static size_t fixtureCallCount;
static dcgmCreateFakeEntities_v2 fixtureCreateRequest;
static unsigned int fixtureInjectGroup;
static unsigned int fixtureInjectEntity;
static dcgmInjectFieldValue_t fixtureInjectValue;
static dcgmSetNvLinkLinkState_v1 fixtureLinkStateRequest;

/* fixtureRecord appends one call letter to the call log. */
static void fixtureRecord(char call)
{
    if (fixtureCallCount + 1 >= sizeof(fixtureCalls)) {
        return;
    }

    fixtureCalls[fixtureCallCount++] = call;
    fixtureCalls[fixtureCallCount] = '\0';
}

void dcgmInjectionFixtureReset(void)
{
    fixtureResult = DCGM_ST_OK;
    fixtureCountOverridden = 0;
    fixtureReturnedCount = 0;
    fixtureCallCount = 0;
    fixtureCalls[0] = '\0';
    memset(&fixtureCreateRequest, 0, sizeof(fixtureCreateRequest));
    fixtureInjectGroup = 0;
    fixtureInjectEntity = 0;
    memset(&fixtureInjectValue, 0, sizeof(fixtureInjectValue));
    memset(&fixtureLinkStateRequest, 0, sizeof(fixtureLinkStateRequest));
}

void dcgmInjectionFixtureSetResult(int status)
{
    fixtureResult = (dcgmReturn_t)status;
}

void dcgmInjectionFixtureSetReturnedCount(unsigned int count)
{
    fixtureCountOverridden = 1;
    fixtureReturnedCount = count;
}

const char *dcgmInjectionFixtureCallLog(void)
{
    return fixtureCalls;
}

unsigned int dcgmInjectionFixtureCreateRequestCount(void)
{
    return fixtureCreateRequest.numToCreate;
}

const dcgmMigHierarchyInfo_t *dcgmInjectionFixtureCreateRequestEntry(unsigned int index)
{
    return &fixtureCreateRequest.entityList[index];
}

unsigned int dcgmInjectionFixtureInjectGroup(void)
{
    return fixtureInjectGroup;
}

unsigned int dcgmInjectionFixtureInjectEntity(void)
{
    return fixtureInjectEntity;
}

const dcgmInjectFieldValue_t *dcgmInjectionFixtureInjectValue(void)
{
    return &fixtureInjectValue;
}

const dcgmSetNvLinkLinkState_v1 *dcgmInjectionFixtureLinkStateRequest(void)
{
    return &fixtureLinkStateRequest;
}

dcgmReturn_t dcgmCreateFakeEntities(dcgmHandle_t handle, dcgmCreateFakeEntities_t *request)
{
    fixtureRecord('c');
    if (handle != INJECTION_FIXTURE_HANDLE || request == NULL || request->version != dcgmCreateFakeEntities_version2
        || request->numToCreate > DCGM_MAX_HIERARCHY_INFO) {
        return DCGM_ST_BADPARAM;
    }

    fixtureCreateRequest = *request;
    if (fixtureResult != DCGM_ST_OK) {
        return fixtureResult;
    }

    for (unsigned int i = 0; i < request->numToCreate; i++) {
        request->entityList[i].entity.entityId = INJECTION_FIXTURE_FIRST_ID + i;
    }
    if (fixtureCountOverridden) {
        request->numToCreate = fixtureReturnedCount;
    }
    return DCGM_ST_OK;
}

/* DCGM exports this name; dcgm_test_apis.h declares it as dcgmEntityInjectFieldValue. */
dcgmReturn_t dcgmInjectEntityFieldValue(dcgmHandle_t handle,
                                        dcgm_field_entity_group_t entityGroupId,
                                        dcgm_field_eid_t entityId,
                                        dcgmInjectFieldValue_t *value)
{
    fixtureRecord('i');
    if (handle != INJECTION_FIXTURE_HANDLE || value == NULL || value->version != dcgmInjectFieldValue_version1) {
        return DCGM_ST_BADPARAM;
    }

    fixtureInjectGroup = (unsigned int)entityGroupId;
    fixtureInjectEntity = (unsigned int)entityId;
    fixtureInjectValue = *value;
    return fixtureResult;
}

dcgmReturn_t dcgmSetEntityNvLinkLinkState(dcgmHandle_t handle, dcgmSetNvLinkLinkState_v1 *request)
{
    fixtureRecord('l');
    if (handle != INJECTION_FIXTURE_HANDLE || request == NULL || request->version != dcgmSetNvLinkLinkState_version1) {
        return DCGM_ST_BADPARAM;
    }

    fixtureLinkStateRequest = *request;
    return fixtureResult;
}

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
#include "dcgm_errors.h"
#include "diagnostic_native_fixture.h"

#include <stdatomic.h>
#include <stdio.h>
#include <string.h>
#include <time.h>

#define FIXTURE_HANDLE ((dcgmHandle_t)0x12345678)
#define FIXTURE_GROUP ((dcgmGpuGrp_t)73)

static unsigned int fixtureHostMinor = 7;
static unsigned int fixtureHostPatch = 1;
static dcgmReturn_t fixtureMultiNodeResult = DCGM_ST_OK;
static dcgmReturn_t fixtureActionResult = DCGM_ST_OK;
static dcgmReturn_t fixtureLevelResult = DCGM_ST_OK;
static dcgmReturn_t fixturePauseResult = DCGM_ST_OK;
static atomic_int fixtureMultiNodeBlocked;
static atomic_int fixtureMultiNodeStarted;
static atomic_int fixtureMultiNodeStopRequested;
static atomic_int fixtureMultiNodeHoldAfterStop;
static atomic_int fixtureMultiNodeStopObserved;
static atomic_int fixtureMultiNodeFinished;
static atomic_flag fixtureCallLock = ATOMIC_FLAG_INIT;
static char fixtureCalls[64];
static size_t fixtureCallCount;

static void fixtureCallLockAcquire(void)
{
    while (atomic_flag_test_and_set_explicit(&fixtureCallLock, memory_order_acquire))
    {
    }
}

static void fixtureCallLockRelease(void)
{
    atomic_flag_clear_explicit(&fixtureCallLock, memory_order_release);
}

static void fixtureRecord(char call)
{
    fixtureCallLockAcquire();
    if (fixtureCallCount + 1 >= sizeof(fixtureCalls))
    {
        fixtureCallLockRelease();
        return;
    }

    fixtureCalls[fixtureCallCount++] = call;
    fixtureCalls[fixtureCallCount] = '\0';
    fixtureCallLockRelease();
}

void dcgmDiagnosticFixtureReset(void)
{
    fixtureHostMinor = 7;
    fixtureHostPatch = 1;
    fixtureMultiNodeResult = DCGM_ST_OK;
    fixtureActionResult = DCGM_ST_OK;
    fixtureLevelResult = DCGM_ST_OK;
    fixturePauseResult = DCGM_ST_OK;
    atomic_store(&fixtureMultiNodeBlocked, 0);
    atomic_store(&fixtureMultiNodeStarted, 0);
    atomic_store(&fixtureMultiNodeStopRequested, 0);
    atomic_store(&fixtureMultiNodeHoldAfterStop, 0);
    atomic_store(&fixtureMultiNodeStopObserved, 0);
    atomic_store(&fixtureMultiNodeFinished, 0);
    fixtureCallCount = 0;
    fixtureCalls[0] = '\0';
}

void dcgmDiagnosticFixtureSetHostVersion(unsigned int minor, unsigned int patch)
{
    fixtureHostMinor = minor;
    fixtureHostPatch = patch;
}

void dcgmDiagnosticFixtureSetMultiNodeResult(int status)
{
    fixtureMultiNodeResult = (dcgmReturn_t)status;
}

void dcgmDiagnosticFixtureSetActionResult(int status)
{
    fixtureActionResult = (dcgmReturn_t)status;
}

void dcgmDiagnosticFixtureSetLevelResult(int status)
{
    fixtureLevelResult = (dcgmReturn_t)status;
}

void dcgmDiagnosticFixtureSetPauseResult(int status)
{
    fixturePauseResult = (dcgmReturn_t)status;
}

void dcgmDiagnosticFixtureSetMultiNodeBlocked(int blocked)
{
    atomic_store(&fixtureMultiNodeBlocked, blocked != 0);
}

void dcgmDiagnosticFixtureSetMultiNodeHoldAfterStop(int hold)
{
    atomic_store(&fixtureMultiNodeHoldAfterStop, hold != 0);
}

int dcgmDiagnosticFixtureMultiNodeStarted(void)
{
    return atomic_load(&fixtureMultiNodeStarted);
}

int dcgmDiagnosticFixtureMultiNodeStopObserved(void)
{
    return atomic_load(&fixtureMultiNodeStopObserved);
}

int dcgmDiagnosticFixtureMultiNodeFinished(void)
{
    return atomic_load(&fixtureMultiNodeFinished);
}

const char *dcgmDiagnosticFixtureCallLog(void)
{
    fixtureCallLockAcquire();
    fixtureCalls[fixtureCallCount] = '\0';
    fixtureCallLockRelease();
    return fixtureCalls;
}

dcgmReturn_t dcgmHostengineVersionInfo(dcgmHandle_t dcgmHandle, dcgmVersionInfo_t *info)
{
    fixtureRecord('H');
    if (dcgmHandle != FIXTURE_HANDLE || info == NULL || info->version != dcgmVersionInfo_version2)
    {
        return DCGM_ST_BADPARAM;
    }

    snprintf(info->rawBuildInfoString,
             sizeof(info->rawBuildInfoString),
             "version:4.%u.%u;fixture:native-diagnostic",
             fixtureHostMinor,
             fixtureHostPatch);
    return DCGM_ST_OK;
}

static void fillMultiNodeResponse(dcgmMnDiagResponse_v2 *response)
{
    memset(response, 0, sizeof(*response));
    response->version = dcgmMnDiagResponse_version2;
    response->numHosts = 2;
    response->numTests = 1;
    response->numErrors = 1;
    response->numInfos = 1;
    response->numEntities = 2;
    response->numResults = 2;

    strcpy(response->hosts[0].hostname, "node-a");
    strcpy(response->hosts[0].dcgmVersion, "4.8.0-a");
    strcpy(response->hosts[0].driverVersion, "driver-a");
    response->hosts[0].numEntities = 1;
    response->hosts[0].entityIndices[0] = 0;
    strcpy(response->hosts[1].hostname, "node-b");
    strcpy(response->hosts[1].dcgmVersion, "4.7.1-b");
    strcpy(response->hosts[1].driverVersion, "driver-b");
    response->hosts[1].numEntities = 1;
    response->hosts[1].entityIndices[0] = 1;

    response->entities[0].entity.entityGroupId = DCGM_FE_GPU;
    response->entities[0].entity.entityId = 7;
    response->entities[0].hostId = 0;
    strcpy(response->entities[0].serialNum, "SERIAL-A");
    strcpy(response->entities[0].skuDeviceId, "SKU-A");
    response->entities[1].entity.entityGroupId = DCGM_FE_GPU;
    response->entities[1].entity.entityId = 19;
    response->entities[1].hostId = 1;
    strcpy(response->entities[1].serialNum, "SERIAL-B");
    strcpy(response->entities[1].skuDeviceId, "SKU-B");

    response->errors[0].entity.entityGroupId = DCGM_FE_GPU;
    response->errors[0].entity.entityId = 19;
    response->errors[0].hostId = 1;
    response->errors[0].testId = 0;
    response->errors[0].code = 42;
    response->errors[0].category = DCGM_FR_EC_HARDWARE_PCIE;
    response->errors[0].severity = DCGM_ERROR_ISOLATE;
    strcpy(response->errors[0].msg, "fixture PCIe diagnostic error");

    response->info[0].entity.entityGroupId = DCGM_FE_GPU;
    response->info[0].entity.entityId = 7;
    response->info[0].hostId = 0;
    response->info[0].testId = 0;
    strcpy(response->info[0].msg, "fixture diagnostic info");

    response->results[0].entity.entityGroupId = DCGM_FE_GPU;
    response->results[0].entity.entityId = 7;
    response->results[0].result = DCGM_DIAG_RESULT_PASS;
    response->results[0].hostId = 0;
    response->results[0].testId = 0;
    response->results[1].entity.entityGroupId = DCGM_FE_GPU;
    response->results[1].entity.entityId = 19;
    response->results[1].result = DCGM_DIAG_RESULT_FAIL;
    response->results[1].hostId = 1;
    response->results[1].testId = 0;

    strcpy(response->tests[0].name, "mnubergemm");
    strcpy(response->tests[0].pluginName, "fixture-mn-plugin");
    response->tests[0].result = DCGM_DIAG_RESULT_WARN;
    response->tests[0].numErrors = 1;
    response->tests[0].numInfo = 1;
    response->tests[0].numResults = 2;
    response->tests[0].errorIndices[0] = 0;
    response->tests[0].infoIndices[0] = 0;
    response->tests[0].resultIndices[0] = 1;
    response->tests[0].resultIndices[1] = 0;
}

dcgmReturn_t dcgmRunMnDiagnostic(dcgmHandle_t dcgmHandle,
                                 dcgmRunMnDiag_v2 const *request,
                                 dcgmMnDiagResponse_v2 *response)
{
    fixtureRecord('M');
    if (dcgmHandle != FIXTURE_HANDLE || request == NULL || response == NULL ||
        request->version != dcgmRunMnDiag_version2 || response->version != dcgmMnDiagResponse_version2 ||
        strcmp(request->hostList[0], "node-a") != 0 || strcmp(request->hostList[1], "node-b") != 0 ||
        request->hostList[2][0] != '\0' || strcmp(request->testName, "mnubergemm") != 0 ||
        strcmp(request->testParms[0], "mnubergemm.time_to_run=60") != 0 || request->testParms[1][0] != '\0')
    {
        return DCGM_ST_BADPARAM;
    }

    if (fixtureMultiNodeResult != DCGM_ST_OK)
    {
        return fixtureMultiNodeResult;
    }

    if (atomic_load(&fixtureMultiNodeBlocked))
    {
        struct timespec delay = { .tv_sec = 0, .tv_nsec = 1000000 };
        atomic_store(&fixtureMultiNodeStarted, 1);
        for (unsigned int i = 0; i < 3000; i++)
        {
            if (atomic_load(&fixtureMultiNodeStopRequested))
            {
                atomic_store(&fixtureMultiNodeStopObserved, 1);
                while (atomic_load(&fixtureMultiNodeHoldAfterStop))
                {
                    nanosleep(&delay, NULL);
                }
                fixtureRecord('R');
                atomic_store(&fixtureMultiNodeFinished, 1);
                return DCGM_ST_DIAG_STOPPED;
            }
            nanosleep(&delay, NULL);
        }
        atomic_store(&fixtureMultiNodeFinished, 1);
        return DCGM_ST_GENERIC_ERROR;
    }

    fillMultiNodeResponse(response);
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmStopMnDiagnostic(dcgmHandle_t dcgmHandle)
{
    fixtureRecord('S');
    if (dcgmHandle != FIXTURE_HANDLE)
    {
        return DCGM_ST_BADPARAM;
    }
    atomic_store(&fixtureMultiNodeStopRequested, 1);
    return DCGM_ST_OK;
}

static void fillDiagnosticResponse(dcgmDiagResponse_v12 *response)
{
    response->numTests = 1;
    response->numErrors = 2;
    response->numInfo = 1;
    response->numCategories = 1;
    response->numEntities = 1;
    response->numResults = 1;
    strcpy(response->dcgmVersion, "4.8.0-fx");
    strcpy(response->driverVersion, "570.42-fixture");
    strcpy(response->categories[0], "Hardware");

    response->entities[0].entity.entityGroupId = DCGM_FE_GPU;
    response->entities[0].entity.entityId = 9;
    strcpy(response->entities[0].serialNum, "DIAG-SERIAL-9");
    strcpy(response->entities[0].skuDeviceId, "SKU-9");

    response->errors[0].entity.entityGroupId = DCGM_FE_GPU;
    response->errors[0].entity.entityId = 9;
    response->errors[0].code = 81;
    response->errors[0].category = DCGM_FR_EC_HARDWARE_PCIE;
    response->errors[0].severity = DCGM_ERROR_ISOLATE;
    response->errors[0].testId = 0;
    strcpy(response->errors[0].msg, "fixture per-GPU diagnostic error");
    response->errors[1].entity.entityGroupId = DCGM_FE_NONE;
    response->errors[1].code = 82;
    response->errors[1].category = DCGM_FR_EC_SOFTWARE_LIBRARY;
    response->errors[1].severity = DCGM_ERROR_MONITOR;
    response->errors[1].testId = DCGM_DIAG_RESPONSE_SYSTEM_ERROR;
    strcpy(response->errors[1].msg, "fixture diagnostic system error");

    response->info[0].entity.entityGroupId = DCGM_FE_GPU;
    response->info[0].entity.entityId = 9;
    strcpy(response->info[0].msg, "fixture diagnostic info");

    response->results[0].entity.entityGroupId = DCGM_FE_GPU;
    response->results[0].entity.entityId = 9;
    response->results[0].result = DCGM_DIAG_RESULT_FAIL;
    response->results[0].testId = 0;

    strcpy(response->tests[0].name, "fixture_pcie");
    strcpy(response->tests[0].pluginName, "fixture-plugin");
    response->tests[0].result = DCGM_DIAG_RESULT_WARN;
    response->tests[0].numErrors = 1;
    response->tests[0].numInfo = 1;
    response->tests[0].categoryIndex = 0;
    response->tests[0].numResults = 1;
    response->tests[0].errorIndices[0] = 0;
    response->tests[0].infoIndices[0] = 0;
    response->tests[0].resultIndices[0] = 0;
    response->tests[0].auxData.version = dcgmDiagTestAuxData_version1;
    strcpy(response->tests[0].auxData.data, "fixture auxiliary data");
}

dcgmReturn_t dcgmActionValidate_v2(dcgmHandle_t dcgmHandle,
                                   dcgmRunDiag_v10 *request,
                                   dcgmDiagResponse_v12 *response)
{
    fixtureRecord('A');
    if (dcgmHandle != FIXTURE_HANDLE || request == NULL || response == NULL ||
        request->version != dcgmRunDiag_version11 || response->version != dcgmDiagResponse_version12 ||
        request->groupId != FIXTURE_GROUP || request->entityIds[0] != '\0')
    {
        return DCGM_ST_BADPARAM;
    }

    if (request->testNames[0][0] == '\0')
    {
        if (request->validate != DCGM_POLICY_VALID_SV_LONG || request->timeoutSeconds != 0 || request->flags != 0 ||
            request->testParms[0][0] != '\0')
        {
            return DCGM_ST_BADPARAM;
        }
    }
    else if (request->validate != DCGM_POLICY_VALID_SV_MED ||
             strcmp(request->testNames[0], "fixture_pcie") != 0 ||
             strcmp(request->testNames[1], "software") != 0 || request->testNames[2][0] != '\0' ||
             strcmp(request->testParms[0], "fixture_pcie.duration=20") != 0 ||
             strcmp(request->testParms[1], "software.mode=fast") != 0 || request->testParms[2][0] != '\0' ||
             request->timeoutSeconds != 45 || request->flags != DCGM_RUN_FLAGS_ENABLE_HEARTBEAT)
    {
        return DCGM_ST_BADPARAM;
    }

    fillDiagnosticResponse(response);
    return fixtureActionResult;
}

dcgmReturn_t dcgmRunDiagnostic(dcgmHandle_t dcgmHandle,
                               dcgmGpuGrp_t groupId,
                               dcgmDiagnosticLevel_t diagLevel,
                               dcgmDiagResponse_v12 *response)
{
    fixtureRecord('L');
    if (dcgmHandle != FIXTURE_HANDLE || groupId != FIXTURE_GROUP || diagLevel != DCGM_DIAG_LVL_XLONG ||
        response == NULL || response->version != dcgmDiagResponse_version12)
    {
        return DCGM_ST_BADPARAM;
    }

    fillDiagnosticResponse(response);
    return fixtureLevelResult;
}

dcgmReturn_t dcgmStopDiagnostic(dcgmHandle_t dcgmHandle)
{
    fixtureRecord('D');
    if (dcgmHandle != FIXTURE_HANDLE)
    {
        return DCGM_ST_BADPARAM;
    }
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmDiagSendHeartbeat(dcgmHandle_t dcgmHandle)
{
    fixtureRecord('B');
    if (dcgmHandle != FIXTURE_HANDLE)
    {
        return DCGM_ST_BADPARAM;
    }
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmProfPause(dcgmHandle_t dcgmHandle)
{
    fixtureRecord('P');
    if (dcgmHandle != FIXTURE_HANDLE)
    {
        return DCGM_ST_BADPARAM;
    }
    return fixturePauseResult;
}

dcgmReturn_t dcgmProfResume(dcgmHandle_t dcgmHandle)
{
    fixtureRecord('R');
    if (dcgmHandle != FIXTURE_HANDLE)
    {
        return DCGM_ST_BADPARAM;
    }
    return DCGM_ST_OK;
}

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
#include "config_health_native_fixture.h"
#include <stdio.h>
#include <string.h>

#define FIXTURE_HANDLE ((dcgmHandle_t)0x12345678)
#define FIXTURE_GROUP ((dcgmGpuGrp_t)73)
#define FIXTURE_STATUS ((dcgmStatus_t)0xCAFE)
#define FIXTURE_HEALTH_ERROR_GROUP ((dcgmGpuGrp_t)74)
#define FIXTURE_HEALTH_SYSTEMS (DCGM_HEALTH_WATCH_PCIE | DCGM_HEALTH_WATCH_NVLINK)

static unsigned int fixtureClientMinor = 8;
static dcgmConfigType_t fixtureConfigType = DCGM_CONFIG_CURRENT_STATE;
static dcgmReturn_t fixtureConfigGetStatus = DCGM_ST_OK;
static unsigned int fixtureConfigGetStatusCount;
static unsigned int fixtureStatusErrorCount;
static dcgmReturn_t fixtureHealthSetStatus = DCGM_ST_OK;
static int fixtureStatusLive;
static char fixtureCalls[128];
static size_t fixtureCallCount;

static void fixtureRecord(char call)
{
    if (fixtureCallCount + 1 >= sizeof(fixtureCalls)) {
        return;
    }

    fixtureCalls[fixtureCallCount++] = call;
    fixtureCalls[fixtureCallCount] = '\0';
}

void dcgmConfigHealthFixtureReset(void)
{
    fixtureClientMinor = 8;
    fixtureConfigType = DCGM_CONFIG_CURRENT_STATE;
    fixtureConfigGetStatus = DCGM_ST_OK;
    fixtureConfigGetStatusCount = 0;
    fixtureStatusErrorCount = 0;
    fixtureHealthSetStatus = DCGM_ST_OK;
    fixtureStatusLive = 0;
    fixtureCallCount = 0;
    fixtureCalls[0] = '\0';
}

void dcgmConfigHealthFixtureSetClientMinor(unsigned int minor)
{
    fixtureClientMinor = minor;
}

void dcgmConfigHealthFixtureSetConfigType(int kind)
{
    fixtureConfigType = (dcgmConfigType_t)kind;
}

void dcgmConfigHealthFixtureSetConfigGetResult(int status, unsigned int statusCount)
{
    fixtureConfigGetStatus = (dcgmReturn_t)status;
    fixtureConfigGetStatusCount = statusCount;
}

void dcgmConfigHealthFixtureSetHealthSetResult(int status)
{
    fixtureHealthSetStatus = (dcgmReturn_t)status;
}

const char *dcgmConfigHealthFixtureCallLog(void)
{
    return fixtureCalls;
}

int dcgmConfigHealthFixtureStatusLive(void)
{
    return fixtureStatusLive;
}

dcgmReturn_t dcgmVersionInfo(dcgmVersionInfo_t *info)
{
    fixtureRecord('v');
    if (info == NULL || info->version != dcgmVersionInfo_version2) {
        return DCGM_ST_BADPARAM;
    }

    snprintf(info->rawBuildInfoString,
             sizeof(info->rawBuildInfoString),
             "version:4.%u.0;fixture:config-health",
             fixtureClientMinor);
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmStatusCreate(dcgmStatus_t *statusHandle)
{
    fixtureRecord('c');
    if (statusHandle == NULL || fixtureStatusLive) {
        return DCGM_ST_BADPARAM;
    }

    fixtureStatusLive = 1;
    *statusHandle = FIXTURE_STATUS;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmStatusClear(dcgmStatus_t statusHandle)
{
    fixtureRecord('l');
    if (!fixtureStatusLive || statusHandle != FIXTURE_STATUS) {
        return DCGM_ST_BADPARAM;
    }

    fixtureStatusErrorCount = 0;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmStatusGetCount(dcgmStatus_t statusHandle, unsigned int *count)
{
    fixtureRecord('n');
    if (!fixtureStatusLive || statusHandle != FIXTURE_STATUS || count == NULL) {
        return DCGM_ST_BADPARAM;
    }

    *count = fixtureStatusErrorCount;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmStatusPopError(dcgmStatus_t statusHandle, dcgmErrorInfo_t *errorInfo)
{
    fixtureRecord('p');
    if (!fixtureStatusLive || statusHandle != FIXTURE_STATUS || errorInfo == NULL || fixtureStatusErrorCount == 0) {
        return DCGM_ST_BADPARAM;
    }

    errorInfo->gpuId = 7;
    errorInfo->fieldId = DCGM_FI_DEV_POWER_MGMT_LIMIT;
    errorInfo->status = DCGM_ST_NOT_SUPPORTED;
    fixtureStatusErrorCount--;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmStatusDestroy(dcgmStatus_t statusHandle)
{
    fixtureRecord('d');
    if (!fixtureStatusLive || statusHandle != FIXTURE_STATUS || fixtureStatusErrorCount != 0) {
        return DCGM_ST_BADPARAM;
    }

    fixtureStatusLive = 0;
    return DCGM_ST_OK;
}

static void fillConfigV2(dcgmConfig_v2 *config)
{
    memset(config, 0, sizeof(*config));
    config->version = dcgmConfig_version2;
    config->gpuId = 9;
    config->eccMode = 1;
    config->computeMode = DCGM_INT32_BLANK;
    config->perfState.syncBoost = 0;
    config->perfState.targetClocks.version = dcgmClockSet_version1;
    config->perfState.targetClocks.memClock = 1800;
    config->perfState.targetClocks.smClock = DCGM_INT32_BLANK;
    config->powerLimit.type = DCGM_CONFIG_POWER_CAP_INDIVIDUAL;
    config->powerLimit.val = 450;
    for (size_t i = 0; i < DCGM_POWER_PROFILE_ARRAY_SIZE; i++) {
        config->workloadPowerProfiles[i] = DCGM_INT32_BLANK;
    }
    config->workloadPowerProfiles[0] = 3;
}

static void fillConfigV3(dcgmConfig_v3 *config)
{
    memset(config, 0, sizeof(*config));
    config->version = dcgmConfig_version3;
    config->gpuId = 7;
    config->eccMode = 0;
    config->computeMode = DCGM_INT32_BLANK;
    config->perfState.syncBoost = 1;
    config->perfState.targetClocks.version = dcgmClockSet_version2;
    config->perfState.targetClocks.memClock = 1200000000;
    config->perfState.targetClocks.smClock = DCGM_INT64_BLANK;
    config->powerLimit.type = DCGM_CONFIG_POWER_BUDGET_GROUP;
    config->powerLimit.val = 350;
    for (size_t i = 0; i < DCGM_POWER_PROFILE_ARRAY_SIZE; i++) {
        config->workloadPowerProfiles[i] = DCGM_INT32_BLANK;
    }
    config->workloadPowerProfiles[1] = 5;
}

dcgmReturn_t dcgmConfigGet(dcgmHandle_t dcgmHandle,
                           dcgmGpuGrp_t groupId,
                           dcgmConfigType_t kind,
                           int count,
                           dcgmConfig_t configList[],
                           dcgmStatus_t statusHandle)
{
    fixtureRecord('g');
    if (dcgmHandle != FIXTURE_HANDLE || groupId != FIXTURE_GROUP || kind != fixtureConfigType ||
        count != DCGM_MAX_NUM_DEVICES || configList == NULL || !fixtureStatusLive || statusHandle != FIXTURE_STATUS) {
        return DCGM_ST_BADPARAM;
    }

    if (fixtureClientMinor < 8) {
        dcgmConfig_v2 *legacy = (dcgmConfig_v2 *)configList;
        for (int i = 0; i < count; i++) {
            if (legacy[i].version != dcgmConfig_version2) {
                return DCGM_ST_BADPARAM;
            }
        }
        fillConfigV2(&legacy[0]);
    } else {
        for (int i = 0; i < count; i++) {
            if (configList[i].version != dcgmConfig_version3) {
                return DCGM_ST_BADPARAM;
            }
        }
        fillConfigV3(&configList[0]);
    }

    fixtureStatusErrorCount = fixtureConfigGetStatusCount;
    return fixtureConfigGetStatus;
}

dcgmReturn_t dcgmConfigSet(dcgmHandle_t dcgmHandle,
                           dcgmGpuGrp_t groupId,
                           dcgmConfig_t *config,
                           dcgmStatus_t statusHandle)
{
    fixtureRecord('s');
    if (dcgmHandle != FIXTURE_HANDLE || groupId != FIXTURE_GROUP || config == NULL ||
        config->version != dcgmConfig_version3 || !fixtureStatusLive || statusHandle != FIXTURE_STATUS ||
        config->eccMode != 1 || config->computeMode != 2 || config->perfState.syncBoost != 1 ||
        config->perfState.targetClocks.version != dcgmClockSet_version2 ||
        config->perfState.targetClocks.memClock != 1200000000 || config->perfState.targetClocks.smClock != 900000000 ||
        config->powerLimit.type != DCGM_CONFIG_POWER_BUDGET_GROUP || config->powerLimit.val != 250 ||
        config->workloadPowerProfiles[2] != 0xA5 || config->workloadPowerProfiles[7] != 0x40000000) {
        return DCGM_ST_BADPARAM;
    }
    for (size_t i = 0; i < DCGM_POWER_PROFILE_ARRAY_SIZE; i++) {
        if (i != 2 && i != 7 && config->workloadPowerProfiles[i] != DCGM_INT32_BLANK) {
            return DCGM_ST_BADPARAM;
        }
    }

    return DCGM_ST_OK;
}

dcgmReturn_t dcgmConfigSetWorkloadPowerProfile(dcgmHandle_t dcgmHandle,
                                                dcgmWorkloadPowerProfile_t *request)
{
    fixtureRecord('w');
    if (dcgmHandle != FIXTURE_HANDLE || request == NULL || request->version != dcgmWorkloadPowerProfile_version1 ||
        request->groupId != FIXTURE_GROUP || request->action != DCGM_WORKLOAD_PROFILE_ACTION_SET_AND_OVERWRITE ||
        request->profileMask[1] != 0x12 || request->profileMask[4] != 0x80000000) {
        return DCGM_ST_BADPARAM;
    }
    for (size_t i = 0; i < DCGM_POWER_PROFILE_ARRAY_SIZE; i++) {
        if (i != 1 && i != 4 && request->profileMask[i] != 0) {
            return DCGM_ST_BADPARAM;
        }
    }

    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetDeviceWorkloadPowerProfileInfo(dcgmHandle_t dcgmHandle,
                                                    unsigned int gpuId,
                                                    dcgmWorkloadPowerProfileProfilesInfo_v1 *profiles,
                                                    dcgmDeviceWorkloadPowerProfilesStatus_v1 *status)
{
    fixtureRecord('q');
    if (dcgmHandle != FIXTURE_HANDLE || gpuId != 9 || profiles == NULL || status == NULL ||
        profiles->version != dcgmWorkloadPowerProfileProfilesInfo_version1 ||
        status->version != dcgmDeviceWorkloadPowerProfilesStatus_version1) {
        return DCGM_ST_BADPARAM;
    }
    for (size_t i = 0; i < DCGM_POWER_PROFILE_MAX_NUM; i++) {
        if (profiles->workloadPowerProfile[i].version != dcgmWorkloadPowerProfileInfo_version1) {
            return DCGM_ST_BADPARAM;
        }
    }

    profiles->profileCount = 2;
    profiles->workloadPowerProfile[0].profileId = DCGM_POWER_PROFILE_COMPUTE;
    profiles->workloadPowerProfile[0].priority = 3;
    profiles->workloadPowerProfile[0].conflictingMask[0] = 0x8;
    profiles->workloadPowerProfile[1].profileId = DCGM_POWER_PROFILE_BALANCED;
    profiles->workloadPowerProfile[1].priority = 9;
    profiles->workloadPowerProfile[1].conflictingMask[1] = 0x4;
    status->profileMask[0] = 0x3;
    status->profileMask[1] = 0x4;
    status->requestedProfileMask[0] = 0x10;
    status->requestedProfileMask[1] = 0x20;
    status->enforcedProfileMask[0] = 0x40;
    status->enforcedProfileMask[1] = 0x80;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmHealthSet_v3(dcgmHandle_t dcgmHandle, dcgmHealthSetParams_v2 const *params)
{
    fixtureRecord('h');
    if (dcgmHandle != FIXTURE_HANDLE || params == NULL || params->version != dcgmHealthSetParams_version2 ||
        params->groupId != FIXTURE_GROUP || params->systems != FIXTURE_HEALTH_SYSTEMS ||
        params->updateInterval != 1500000 || params->maxKeepAge != 17.25) {
        return DCGM_ST_BADPARAM;
    }

    return fixtureHealthSetStatus;
}

dcgmReturn_t dcgmHealthGetSupportedSystems(dcgmHandle_t dcgmHandle,
                                            dcgmHealthSupportedSystems_t *supportedSystems)
{
    fixtureRecord('u');
    if (dcgmHandle != FIXTURE_HANDLE || supportedSystems == NULL ||
        supportedSystems->version != dcgmHealthSupportedSystems_version1) {
        return DCGM_ST_BADPARAM;
    }

    supportedSystems->systems = DCGM_HEALTH_WATCH_PCIE | DCGM_HEALTH_WATCH_NVLINK | DCGM_HEALTH_WATCH_MEM;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmHealthCheck(dcgmHandle_t dcgmHandle,
                             dcgmGpuGrp_t groupId,
                             dcgmHealthResponse_t *response)
{
    fixtureRecord('k');
    if (dcgmHandle != FIXTURE_HANDLE || response == NULL || response->version != dcgmHealthResponse_version5 ||
        (groupId != FIXTURE_GROUP && groupId != FIXTURE_HEALTH_ERROR_GROUP)) {
        return DCGM_ST_BADPARAM;
    }
    if (groupId == FIXTURE_HEALTH_ERROR_GROUP) {
        return DCGM_ST_GENERIC_ERROR;
    }

    memset(response, 0, sizeof(*response));
    response->version = dcgmHealthResponse_version5;
    response->overallHealth = DCGM_HEALTH_RESULT_FAIL;
    response->incidentCount = 1;
    response->incidents[0].system = DCGM_HEALTH_WATCH_PCIE;
    response->incidents[0].health = DCGM_HEALTH_RESULT_FAIL;
    response->incidents[0].error.code = DCGM_FR_PCI_REPLAY_RATE;
    strcpy(response->incidents[0].error.msg, "fixture PCIe replay incident");
    response->incidents[0].entityInfo.entityGroupId = DCGM_FE_GPU;
    response->incidents[0].entityInfo.entityId = 9;
    return DCGM_ST_OK;
}

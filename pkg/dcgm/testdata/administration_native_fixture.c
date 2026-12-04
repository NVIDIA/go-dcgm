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

#include <stdlib.h>
#include <string.h>

#define TEST_HANDLE ((dcgmHandle_t)0x12345678)

dcgmReturn_t dcgmHostengineIsHealthy(dcgmHandle_t handle, dcgmHostengineHealth_t *health)
{
    if (handle != TEST_HANDLE || health == NULL || health->version != dcgmHostengineHealth_version)
        return DCGM_ST_BADPARAM;
    health->overallHealth = 1;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmHostengineSetLoggingSeverity(dcgmHandle_t handle, dcgmSettingsSetLoggingSeverity_t *request)
{
    if (handle != TEST_HANDLE || request == NULL || request->version != dcgmSettingsSetLoggingSeverity_version
        || request->targetLogger != 1 || request->targetSeverity != DcgmLoggingSeverityDebug)
        return DCGM_ST_BADPARAM;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmHostengineEnvironmentVariableInfo(dcgmHandle_t handle, dcgmEnvVarInfo_t *request)
{
    if (handle != TEST_HANDLE || request == NULL || request->version != dcgmEnvVarInfo_version)
        return DCGM_ST_BADPARAM;
    if (strcmp(request->envVarName, "DCGM_DIAG_REMOVED") != 0)
        return DCGM_ST_BADPARAM;
    char const *value = getenv("DCGM_DIAG_REMOVED");
    if (value == NULL)
    {
        request->ret = DCGM_ST_NOT_CONFIGURED;
        return DCGM_ST_OK;
    }
    if (strlen(value) >= sizeof(request->envVarValue))
        return DCGM_ST_BADPARAM;
    request->ret = DCGM_ST_OK;
    strcpy(request->envVarValue, value);
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmModuleGetStatuses(dcgmHandle_t handle, dcgmModuleGetStatuses_t *response)
{
    if (handle != TEST_HANDLE || response == NULL || response->version != dcgmModuleGetStatuses_version)
        return DCGM_ST_BADPARAM;
    response->numStatuses = 2;
    response->statuses[0].id = DcgmModuleIdCore;
    response->statuses[0].status = DcgmModuleStatusLoaded;
    response->statuses[1].id = DcgmModuleIdProfiling;
    response->statuses[1].status = DcgmModuleStatusNotLoaded;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmModuleIdToName(dcgmModuleId_t id, char const **name)
{
    if (name == NULL || (id != DcgmModuleIdProfiling && id != DcgmModuleIdIntrospect))
        return DCGM_ST_BADPARAM;
    if (id == DcgmModuleIdIntrospect)
        return DCGM_ST_NOT_CONFIGURED;
    *name = "profiling";
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmModuleDenylist(dcgmHandle_t handle, dcgmModuleId_t id)
{
    if (handle != TEST_HANDLE || (id != DcgmModuleIdProfiling && id != DcgmModuleIdCore))
        return DCGM_ST_BADPARAM;
    return id == DcgmModuleIdCore ? DCGM_ST_IN_USE : DCGM_ST_OK;
}

dcgmReturn_t dcgmGroupGetAllIds(dcgmHandle_t handle, dcgmGpuGrp_t ids[], unsigned int *count)
{
    if (handle != TEST_HANDLE || ids == NULL || count == NULL || *count != DCGM_MAX_NUM_GROUPS)
        return DCGM_ST_BADPARAM;
    ids[0] = (dcgmGpuGrp_t)17;
    ids[1] = (dcgmGpuGrp_t)42;
    *count = 2;
    return DCGM_ST_OK;
}

static void setFieldGroup(dcgmFieldGroupInfo_t *group, dcgmFieldGrp_t id, char const *name,
                          unsigned short first, unsigned short second)
{
    group->version = dcgmFieldGroupInfo_version;
    group->fieldGroupId = id;
    group->numFieldIds = 2;
    strcpy(group->fieldGroupName, name);
    group->fieldIds[0] = first;
    group->fieldIds[1] = second;
}

dcgmReturn_t dcgmFieldGroupGetInfo(dcgmHandle_t handle, dcgmFieldGroupInfo_t *response)
{
    if (handle != TEST_HANDLE || response == NULL || response->version != dcgmFieldGroupInfo_version)
        return DCGM_ST_BADPARAM;
    if (response->fieldGroupId == (dcgmFieldGrp_t)59)
        return DCGM_ST_NOT_CONFIGURED;
    if (response->fieldGroupId != (dcgmFieldGrp_t)58)
        return DCGM_ST_BADPARAM;
    setFieldGroup(response, (dcgmFieldGrp_t)58, "power", DCGM_FI_DEV_BOARD_POWER_WATTS, DCGM_FI_DEV_GPU_TEMP_CELSIUS);
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmFieldGroupGetAll(dcgmHandle_t handle, dcgmAllFieldGroup_t *response)
{
    if (handle != TEST_HANDLE || response == NULL || response->version != dcgmAllFieldGroup_version)
        return DCGM_ST_BADPARAM;
    response->numFieldGroups = 2;
    setFieldGroup(&response->fieldGroups[0], (dcgmFieldGrp_t)58, "power", DCGM_FI_DEV_BOARD_POWER_WATTS, DCGM_FI_DEV_GPU_TEMP_CELSIUS);
    setFieldGroup(&response->fieldGroups[1], (dcgmFieldGrp_t)61, "clocks", DCGM_FI_DEV_SM_CLOCK_HERTZ, DCGM_FI_DEV_MEMORY_CLOCK_HERTZ);
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetGroupTopology(dcgmHandle_t handle, dcgmGpuGrp_t group, dcgmGroupTopology_v2 *response)
{
    if (handle != TEST_HANDLE || (group != (dcgmGpuGrp_t)42 && group != (dcgmGpuGrp_t)59)
        || response == NULL || response->version != dcgmGroupTopology_version2)
        return DCGM_ST_BADPARAM;
    if (group == (dcgmGpuGrp_t)59)
        return DCGM_ST_NOT_CONFIGURED;
    response->groupCpuAffinityMask[0] = 0xf0;
    response->groupCpuAffinityMask[1] = 0x100000000ULL;
    response->numaOptimalFlag = 1;
    response->slowestPath = DCGM_TOPOLOGY_HOSTBRIDGE;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmSelectGpusByTopology(dcgmHandle_t handle, uint64_t input, uint32_t count,
                                    uint64_t *output, uint64_t hints)
{
    uint64_t peers = (UINT64_C(1) << 11) | (UINT64_C(1) << 63);
    if (handle != TEST_HANDLE || output == NULL || hints != DCGM_TOPO_HINT_F_IGNOREHEALTH
        || input != (peers | (UINT64_C(1) << 2)))
        return DCGM_ST_BADPARAM;
    if (count == 3)
        return DCGM_ST_NOT_SUPPORTED;
    if (count != 2)
        return DCGM_ST_BADPARAM;
    *output = peers;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetGpuChipArchitecture(dcgmHandle_t handle, unsigned int gpu, dcgmChipArchitecture_t *architecture)
{
    if (handle != TEST_HANDLE || (gpu != 11 && gpu != 2) || architecture == NULL)
        return DCGM_ST_BADPARAM;
    if (gpu == 2)
        return DCGM_ST_NOT_CONFIGURED;
    *architecture = DCGM_CHIP_ARCH_HOPPER;
    return DCGM_ST_OK;
}

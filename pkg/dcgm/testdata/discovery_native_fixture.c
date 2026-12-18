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

#include <string.h>

#define FIXTURE_HANDLE ((dcgmHandle_t)0x12345678)
#define FAILURE_HANDLE ((dcgmHandle_t)0x12345679)
#define UNSUPPORTED_HANDLE ((dcgmHandle_t)0x1234567a)

/* dcgmNativeFixtureGuestVGPU, when set, makes GPU 11 answer like a guest vGPU:
   DCGM reports its serial, CPU affinity and PCIe link as not supported. */
int dcgmNativeFixtureGuestVGPU;

/* dcgmNativeFixtureSetGuestVGPU turns the guest vGPU answers for GPU 11 on or off. */
void dcgmNativeFixtureSetGuestVGPU(int enabled)
{
    dcgmNativeFixtureGuestVGPU = enabled;
}

static int validHandle(dcgmHandle_t dcgmHandle)
{
    return dcgmHandle == FIXTURE_HANDLE || dcgmHandle == FAILURE_HANDLE;
}

dcgmReturn_t dcgmGetAllDevices(dcgmHandle_t dcgmHandle, unsigned int gpuIdList[DCGM_MAX_NUM_DEVICES], int *count)
{
    if (!validHandle(dcgmHandle) || gpuIdList == NULL || count == NULL || *count != 0) {
        return DCGM_ST_BADPARAM;
    }
    if (dcgmHandle == FAILURE_HANDLE) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    gpuIdList[0] = 2;
    gpuIdList[1] = 7;
    gpuIdList[2] = 11;
    *count = 3;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetAllSupportedDevices(dcgmHandle_t dcgmHandle,
                                        unsigned int gpuIdList[DCGM_MAX_NUM_DEVICES], int *count)
{
    if (!validHandle(dcgmHandle) || gpuIdList == NULL || count == NULL || *count != 0) {
        return DCGM_ST_BADPARAM;
    }
    if (dcgmHandle == FAILURE_HANDLE) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    gpuIdList[0] = 2;
    gpuIdList[1] = 11;
    *count = 2;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetDeviceAttributes(dcgmHandle_t dcgmHandle, unsigned int gpuId,
                                     dcgmDeviceAttributes_t *attributes)
{
    if (!validHandle(dcgmHandle) || (gpuId != 7 && gpuId != 11) || attributes == NULL ||
        attributes->version != dcgmDeviceAttributes_version3) {
        return DCGM_ST_BADPARAM;
    }
    if (dcgmHandle == FAILURE_HANDLE) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    dcgmDeviceAttributes_v3 *device = (dcgmDeviceAttributes_v3 *)attributes;
    memset(device, 0, sizeof(*device));
    device->version = dcgmDeviceAttributes_version3;
    device->powerLimits.version = dcgmDevicePowerLimits_version1;
    device->powerLimits.defaultPowerLimit = 425;
    device->identifiers.version = dcgmDeviceIdentifiers_version1;
    strcpy(device->identifiers.brandName, "NVIDIA");
    strcpy(device->identifiers.deviceName, "Test Hopper");
    strcpy(device->identifiers.pciBusId, "00000000:07:00.0");
    strcpy(device->identifiers.serial, "SN-0007");
    strcpy(device->identifiers.uuid, "GPU-DCGM-NATIVE-0007");
    strcpy(device->identifiers.vbios, "96.00.A1.00.01");
    strcpy(device->identifiers.inforomImageVersion, "1.2.3");
    strcpy(device->identifiers.driverVersion, "555.42.02");
    device->memoryUsage.version = dcgmDeviceMemoryUsage_version1;
    device->memoryUsage.bar1Total = 16384;
    device->memoryUsage.fbTotal = 81920;
    if (gpuId == 11) {
        /* GPU 11 is supported and usable, so GetDeviceInfo also reads its affinity and PCIe link. */
        strcpy(device->identifiers.pciBusId, "00000000:0b:00.0");
        strcpy(device->identifiers.serial, "SN-0011");
        strcpy(device->identifiers.uuid, "GPU-DCGM-NATIVE-0011");
        if (dcgmNativeFixtureGuestVGPU) {
            strcpy(device->identifiers.serial, DCGM_STR_NOT_SUPPORTED);
        }
    }
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetGpuStatus(dcgmHandle_t dcgmHandle, unsigned int gpuId, DcgmEntityStatus_t *status)
{
    if (!validHandle(dcgmHandle) || (gpuId != 7 && gpuId != 11) || status == NULL) {
        return DCGM_ST_BADPARAM;
    }
    if (dcgmHandle == FAILURE_HANDLE) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    *status = gpuId == 11 ? DcgmEntityStatusOk : DcgmEntityStatusDisabled;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetEntityGroupEntities(dcgmHandle_t dcgmHandle, dcgm_field_entity_group_t entityGroup,
                                        dcgm_field_eid_t *entities, int *numEntities, unsigned int flags)
{
    if (!validHandle(dcgmHandle) || entities == NULL || numEntities == NULL ||
        *numEntities != DCGM_ENTITY_GROUP_ENTITIES_MAX || flags != 0) {
        return DCGM_ST_BADPARAM;
    }
    if (dcgmHandle == FAILURE_HANDLE) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    if (entityGroup == DCGM_FE_GPU) {
        entities[0] = 2;
        entities[1] = 7;
        entities[2] = 11;
        *numEntities = 3;
        return DCGM_ST_OK;
    }
    if (entityGroup == DCGM_FE_SWITCH) {
        entities[0] = 4;
        entities[1] = 9;
        *numEntities = 2;
        return DCGM_ST_OK;
    }
    return DCGM_ST_NOT_SUPPORTED;
}

static void setCpuV1(dcgmCpuHierarchy_v1 *hierarchy, unsigned int cpuId, uint64_t firstMask,
                     uint64_t secondMask)
{
    hierarchy->numCpus++;
    struct dcgmCpuHierarchyCpu_v1 *cpu = &hierarchy->cpus[hierarchy->numCpus - 1];
    cpu->cpuId = cpuId;
    cpu->ownedCores.version = dcgmCpuHierarchyOwnedCores_version1;
    cpu->ownedCores.bitmask[0] = firstMask;
    cpu->ownedCores.bitmask[1] = secondMask;
}

dcgmReturn_t dcgmGetCpuHierarchy(dcgmHandle_t dcgmHandle, dcgmCpuHierarchy_v1 *hierarchy)
{
    if (!validHandle(dcgmHandle) || hierarchy == NULL || hierarchy->version != dcgmCpuHierarchy_version1) {
        return DCGM_ST_BADPARAM;
    }

    memset(hierarchy, 0, sizeof(*hierarchy));
    hierarchy->version = dcgmCpuHierarchy_version1;
    if (dcgmHandle == FAILURE_HANDLE) {
        setCpuV1(hierarchy, 99, 0x1234000000000001ULL, 0);
        return DCGM_ST_NOT_CONFIGURED;
    }

    setCpuV1(hierarchy, 5, 0x9000000000000001ULL, 0x05060708090a0b0cULL);
    hierarchy->cpus[0].ownedCores.bitmask[DCGM_CPU_CORE_BITMASK_COUNT_V1 - 1] = 0x8000000000000001ULL;
    setCpuV1(hierarchy, 17, 0x1122334455667788ULL, 0x8877665544332211ULL);
    return DCGM_ST_OK;
}

static void setCpuV2(dcgmCpuHierarchy_v2 *hierarchy, unsigned int cpuId, const char *serial,
                     uint64_t firstMask, uint64_t secondMask)
{
    hierarchy->numCpus++;
    struct dcgmCpuHierarchyCpu_v2 *cpu = &hierarchy->cpus[hierarchy->numCpus - 1];
    cpu->cpuId = cpuId;
    cpu->ownedCores.version = dcgmCpuHierarchyOwnedCores_version1;
    cpu->ownedCores.bitmask[0] = firstMask;
    cpu->ownedCores.bitmask[1] = secondMask;
    memcpy(cpu->serial, serial, strlen(serial) + 1);
}

dcgmReturn_t dcgmGetCpuHierarchy_v2(dcgmHandle_t dcgmHandle, dcgmCpuHierarchy_v2 *hierarchy)
{
    if (!validHandle(dcgmHandle) || hierarchy == NULL || hierarchy->version != dcgmCpuHierarchy_version2) {
        return DCGM_ST_BADPARAM;
    }

    memset(hierarchy, 0, sizeof(*hierarchy));
    hierarchy->version = dcgmCpuHierarchy_version2;
    if (dcgmHandle == FAILURE_HANDLE) {
        setCpuV2(hierarchy, 88, "CPU-PARTIAL-0088", 0x8081828384858687ULL, 0);
        return DCGM_ST_NOT_CONFIGURED;
    }

    setCpuV2(hierarchy, 23, "CPU-SERIAL-0023", 0x0102030405060708ULL, 0);
    hierarchy->cpus[0].ownedCores.bitmask[DCGM_CPU_CORE_BITMASK_COUNT_V1 - 1] = 0x1020304050607080ULL;
    setCpuV2(hierarchy, 31, "CPU-SERIAL-0031", 0xfedcba9876543210ULL, 0x0f1e2d3c4b5a6978ULL);
    return DCGM_ST_OK;
}

static void setMigEntity(dcgmMigHierarchyInfo_v2 *entry, dcgm_field_entity_group_t entityGroup,
                         unsigned int entityId, dcgm_field_entity_group_t parentGroup, unsigned int parentId,
                         const char *gpuUuid, unsigned int gpuIndex, unsigned int instanceId,
                         unsigned int computeInstanceId, unsigned int profileId, unsigned int profileSlices)
{
    entry->entity.entityGroupId = entityGroup;
    entry->entity.entityId = entityId;
    entry->parent.entityGroupId = parentGroup;
    entry->parent.entityId = parentId;
    memcpy(entry->info.gpuUuid, gpuUuid, strlen(gpuUuid) + 1);
    entry->info.nvmlGpuIndex = gpuIndex;
    entry->info.nvmlInstanceId = instanceId;
    entry->info.nvmlComputeInstanceId = computeInstanceId;
    entry->info.nvmlMigProfileId = profileId;
    entry->info.nvmlProfileSlices = profileSlices;
}

dcgmReturn_t dcgmGetGpuInstanceHierarchy(dcgmHandle_t dcgmHandle, dcgmMigHierarchy_v2 *hierarchy)
{
    if (!validHandle(dcgmHandle) || hierarchy == NULL || hierarchy->version != dcgmMigHierarchy_version2) {
        return DCGM_ST_BADPARAM;
    }

    memset(hierarchy, 0, sizeof(*hierarchy));
    hierarchy->version = dcgmMigHierarchy_version2;
    if (dcgmHandle == FAILURE_HANDLE) {
        hierarchy->count = 1;
        setMigEntity(&hierarchy->entityList[0], DCGM_FE_GPU_I, 42, DCGM_FE_GPU, 11,
                     "GPU-UUID-PARTIAL", 11, 3, 0xFFFFFFFFu, 18, 7);
        return DCGM_ST_NOT_CONFIGURED;
    }

    hierarchy->count = 4;
    setMigEntity(&hierarchy->entityList[0], DCGM_FE_GPU, 4, DCGM_FE_NONE, 0,
                 "GPU-UUID-004", 4, 0xFFFFFFFFu, 0xFFFFFFFFu, 0xFFFFFFFFu, 0);
    setMigEntity(&hierarchy->entityList[1], DCGM_FE_GPU_I, 22, DCGM_FE_GPU, 4,
                 "GPU-UUID-004", 4, 2, 0xFFFFFFFFu, 12, 4);
    setMigEntity(&hierarchy->entityList[2], DCGM_FE_GPU_CI, 23, DCGM_FE_GPU_I, 22,
                 "GPU-UUID-004", 4, 2, 7, 31, 4);
    setMigEntity(&hierarchy->entityList[3], DCGM_FE_GPU_I, 41, DCGM_FE_GPU, 11,
                 "GPU-UUID-011", 11, 3, 0xFFFFFFFFu, 18, 7);
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetDeviceTopology(dcgmHandle_t dcgmHandle, unsigned int gpuId,
                                   dcgmDeviceTopology_v2 *topology)
{
    if ((dcgmHandle != FIXTURE_HANDLE && dcgmHandle != FAILURE_HANDLE && dcgmHandle != UNSUPPORTED_HANDLE) ||
        (gpuId != 11 && gpuId != 12 && gpuId != 14 && gpuId != 16) || topology == NULL || topology->version != dcgmDeviceTopology_version2) {
        return DCGM_ST_BADPARAM;
    }
    if (dcgmHandle == UNSUPPORTED_HANDLE) {
        return DCGM_ST_NOT_SUPPORTED;
    }
    if (dcgmHandle == FAILURE_HANDLE) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    memset(topology, 0, sizeof(*topology));
    topology->version = dcgmDeviceTopology_version2;
    if (gpuId == 14 || gpuId == 12) {
        topology->numGpus = 2;
        topology->gpuPaths[0].gpuId = gpuId == 14 ? 7 : 6;
        topology->gpuPaths[0].path = DCGM_TOPOLOGY_SINGLE | DCGM_TOPOLOGY_NVLINK2;
        topology->gpuPaths[1].gpuId = 11;
        topology->gpuPaths[1].path = DCGM_TOPOLOGY_HOSTBRIDGE;
    }
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetNvLinkLinkStatus(dcgmHandle_t dcgmHandle, dcgmNvLinkStatus_v5 *linkStatus)
{
    if ((dcgmHandle != FIXTURE_HANDLE && dcgmHandle != FAILURE_HANDLE && dcgmHandle != UNSUPPORTED_HANDLE) ||
        linkStatus == NULL || linkStatus->version != dcgmNvLinkStatus_version5 || linkStatus->numGpus != 0 ||
        linkStatus->numNvSwitches != 0) {
        return DCGM_ST_BADPARAM;
    }
    if (dcgmHandle == UNSUPPORTED_HANDLE) {
        return DCGM_ST_NOT_SUPPORTED;
    }
    if (dcgmHandle == FAILURE_HANDLE) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    memset(linkStatus, 0, sizeof(*linkStatus));
    linkStatus->version = dcgmNvLinkStatus_version5;
    linkStatus->numGpus = 2;
    linkStatus->numNvSwitches = 1;
    linkStatus->gpus[0].entityId = 5;
    linkStatus->gpus[1].entityId = 14;
    for (unsigned int i = 0; i < DCGM_NVLINK_MAX_LINKS_PER_GPU; i++) {
        linkStatus->gpus[0].linkState[i] = (dcgmNvLinkLinkState_t)(i % 4);
        linkStatus->gpus[1].linkState[i] = (dcgmNvLinkLinkState_t)((i + 1) % 4);
    }
    linkStatus->nvSwitches[0].entityId = 3;
    for (unsigned int i = 0; i < DCGM_NVLINK_MAX_LINKS_PER_NVSWITCH; i++) {
        linkStatus->nvSwitches[0].linkState[i] = (dcgmNvLinkLinkState_t)((i + 2) % 4);
    }
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmGetNvLinkP2PStatus(dcgmHandle_t dcgmHandle, dcgmNvLinkP2PStatus_v1 *linkStatus)
{
    if ((dcgmHandle != FIXTURE_HANDLE && dcgmHandle != FAILURE_HANDLE && dcgmHandle != UNSUPPORTED_HANDLE) ||
        linkStatus == NULL || linkStatus->version != dcgmNvLinkP2PStatus_version1 || linkStatus->numGpus != 0) {
        return DCGM_ST_BADPARAM;
    }
    if (dcgmHandle == UNSUPPORTED_HANDLE) {
        return DCGM_ST_NOT_SUPPORTED;
    }
    if (dcgmHandle == FAILURE_HANDLE) {
        return DCGM_ST_NOT_CONFIGURED;
    }

    memset(linkStatus, 0, sizeof(*linkStatus));
    linkStatus->version = dcgmNvLinkP2PStatus_version1;
    linkStatus->numGpus = 2;
    linkStatus->gpus[0].entityId = 5;
    linkStatus->gpus[0].linkStatus[0] = DcgmNvLinkP2pStatusOK;
    linkStatus->gpus[0].linkStatus[1] = DcgmNvLinkP2pStatusDisabledByRegKey;
    linkStatus->gpus[1].entityId = 14;
    linkStatus->gpus[1].linkStatus[0] = DcgmNvLinkP2pStatusGpuNotSupported;
    linkStatus->gpus[1].linkStatus[1] = DcgmNvLinkP2pStatusTopologyNotSupported;
    return DCGM_ST_OK;
}

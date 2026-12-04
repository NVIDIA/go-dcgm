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
#include "dcgm_structs.h"
#include "stats_native_fixture.h"
#include <string.h>

#define STATS_FIXTURE_HANDLE ((dcgmHandle_t)0x24681357)
#define STATS_FIXTURE_GROUP ((dcgmGpuGrp_t)43)

enum statsFixtureOperation
{
    STATS_FIXTURE_JOB_WATCH = 1,
    STATS_FIXTURE_JOB_START,
    STATS_FIXTURE_JOB_STOP,
    STATS_FIXTURE_JOB_REMOVE,
    STATS_FIXTURE_JOB_REMOVE_ALL,
    STATS_FIXTURE_JOB_STATS,
    STATS_FIXTURE_PID_WATCH,
    STATS_FIXTURE_PID_INFO,
    STATS_FIXTURE_PROFILE_GROUPS,
    STATS_FIXTURE_INTROSPECT_MEMORY,
    STATS_FIXTURE_INTROSPECT_CPU,
    STATS_FIXTURE_FIELD_SUMMARY,
};

static unsigned int statsFixtureCalls[STATS_FIXTURE_FIELD_SUMMARY + 1];
static int statsFixtureFailureOperation;
static dcgmReturn_t statsFixtureFailureStatus;
static int statsJobWatched;
static int statsJobExists;
static int statsJobStopped;

void statsNativeFixtureReset(void)
{
    memset(statsFixtureCalls, 0, sizeof(statsFixtureCalls));
    statsFixtureFailureOperation = 0;
    statsFixtureFailureStatus = DCGM_ST_OK;
    statsJobWatched = 0;
    statsJobExists = 0;
    statsJobStopped = 0;
}

void statsNativeFixtureSetFailure(int operation, int status)
{
    statsFixtureFailureOperation = operation;
    statsFixtureFailureStatus = (dcgmReturn_t)status;
}

void statsNativeFixtureClearFailure(void)
{
    statsFixtureFailureOperation = 0;
    statsFixtureFailureStatus = DCGM_ST_OK;
}

unsigned int statsNativeFixtureCallCount(int operation)
{
    if (operation < 0 || operation > STATS_FIXTURE_FIELD_SUMMARY) {
        return 0;
    }
    return statsFixtureCalls[operation];
}

static dcgmReturn_t statsFixtureResult(int operation)
{
    statsFixtureCalls[operation]++;
    if (statsFixtureFailureOperation == operation) {
        return statsFixtureFailureStatus;
    }
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmWatchJobFields(dcgmHandle_t dcgmHandle,
                                dcgmGpuGrp_t groupId,
                                long long updateFreq,
                                double maxKeepAge,
                                int maxKeepSamples)
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || groupId != STATS_FIXTURE_GROUP || updateFreq != 1250 ||
        maxKeepAge != 1.5 || maxKeepSamples != 7) {
        return DCGM_ST_BADPARAM;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_JOB_WATCH);
    if (status == DCGM_ST_OK) {
        statsJobWatched = 1;
    }
    return status;
}

dcgmReturn_t dcgmJobStartStats(dcgmHandle_t dcgmHandle, dcgmGpuGrp_t groupId, char jobId[64])
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || groupId != STATS_FIXTURE_GROUP || jobId == NULL ||
        strcmp(jobId, "stats-job") != 0) {
        return DCGM_ST_BADPARAM;
    }
    if (!statsJobWatched || statsJobExists) {
        return DCGM_ST_BADPARAM;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_JOB_START);
    if (status == DCGM_ST_OK) {
        statsJobExists = 1;
        statsJobStopped = 0;
    }
    return status;
}

dcgmReturn_t dcgmJobStopStats(dcgmHandle_t dcgmHandle, char jobId[64])
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || jobId == NULL || strcmp(jobId, "stats-job") != 0) {
        return DCGM_ST_BADPARAM;
    }
    if (!statsJobExists || statsJobStopped) {
        return DCGM_ST_BADPARAM;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_JOB_STOP);
    if (status == DCGM_ST_OK) {
        statsJobStopped = 1;
    }
    return status;
}

dcgmReturn_t dcgmJobRemove(dcgmHandle_t dcgmHandle, char jobId[64])
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || jobId == NULL || strcmp(jobId, "stats-job") != 0) {
        return DCGM_ST_BADPARAM;
    }
    if (!statsJobExists || !statsJobStopped) {
        return DCGM_ST_BADPARAM;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_JOB_REMOVE);
    if (status == DCGM_ST_OK) {
        statsJobExists = 0;
        statsJobStopped = 0;
    }
    return status;
}

dcgmReturn_t dcgmJobRemoveAll(dcgmHandle_t dcgmHandle)
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE) {
        return DCGM_ST_BADPARAM;
    }
    if (!statsJobExists) {
        return DCGM_ST_BADPARAM;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_JOB_REMOVE_ALL);
    if (status == DCGM_ST_OK) {
        statsJobExists = 0;
        statsJobStopped = 0;
    }
    return status;
}

static void fillJobGpu(dcgmGpuUsageInfo_t *gpu, unsigned int id, long long offset)
{
    gpu->gpuId = id;
    gpu->energyConsumed = 17000 + offset;
    gpu->powerUsage = (dcgmStatSummaryFp64_t){10.25 + offset, 20.5 + offset, 15.75 + offset};
    gpu->pcieRxBandwidth = (dcgmStatSummaryInt64_t){100 + offset, 200 + offset, 150 + offset};
    gpu->pcieTxBandwidth = (dcgmStatSummaryInt64_t){300 + offset, 400 + offset, 350 + offset};
    gpu->pcieReplays = 40 + offset;
    gpu->startTime = 1700000000000000LL + offset;
    gpu->endTime = 1700000100000000LL + offset;
    gpu->smUtilization = (dcgmStatSummaryInt32_t){10 + offset, 90 + offset, 50 + offset};
    gpu->memoryUtilization = (dcgmStatSummaryInt32_t){20 + offset, 80 + offset, 40 + offset};
    gpu->eccSingleBit = 3 + offset;
    gpu->eccDoubleBit = 4 + offset;
    gpu->memoryClock = (dcgmStatSummaryInt32_t){1000 + offset, 2000 + offset, 1500 + offset};
    gpu->smClock = (dcgmStatSummaryInt32_t){1200 + offset, 2200 + offset, 1700 + offset};
    gpu->numXidCriticalErrors = 2;
    gpu->xidCriticalErrorsTs[0] = 1700000050000000LL + offset;
    gpu->xidCriticalErrorsTs[1] = 1700000050000100LL + offset;
    gpu->numComputePids = 1;
    gpu->computePidInfo[0] = (dcgmProcessUtilInfo_t){1000 + (unsigned int)offset, 25.25 + offset, 50.5 + offset};
    gpu->numGraphicsPids = 1;
    gpu->graphicsPidInfo[0] = (dcgmProcessUtilInfo_t){2000 + (unsigned int)offset, 12.5 + offset, 37.75 + offset};
    gpu->maxGpuMemoryUsed = 123456 + offset;
    gpu->powerViolationTime = 101 + offset;
    gpu->thermalViolationTime = 102 + offset;
    gpu->reliabilityViolationTime = 103 + offset;
    gpu->boardLimitViolationTime = 104 + offset;
    gpu->lowUtilizationTime = 105 + offset;
    gpu->syncBoostTime = 106 + offset;
    gpu->overallHealth = DCGM_HEALTH_RESULT_WARN;
    gpu->incidentCount = 1;
    gpu->systems[0].system = DCGM_HEALTH_WATCH_PCIE;
    gpu->systems[0].health = DCGM_HEALTH_RESULT_FAIL;
}

dcgmReturn_t dcgmJobGetStats(dcgmHandle_t dcgmHandle, char jobId[64], dcgmJobInfo_t *jobInfo)
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || jobId == NULL || strcmp(jobId, "stats-job") != 0 || jobInfo == NULL ||
        jobInfo->version != dcgmJobInfo_version) {
        return DCGM_ST_BADPARAM;
    }
    if (!statsJobExists) {
        return DCGM_ST_NOT_CONFIGURED;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_JOB_STATS);
    if (status != DCGM_ST_OK) {
        return status;
    }

    memset(jobInfo, 0, sizeof(*jobInfo));
    jobInfo->version = dcgmJobInfo_version;
    jobInfo->numGpus = 2;
    fillJobGpu(&jobInfo->summary, 99, 0);
    fillJobGpu(&jobInfo->gpus[0], 3, 1);
    fillJobGpu(&jobInfo->gpus[1], 8, 2);
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmWatchPidFields(dcgmHandle_t dcgmHandle,
                                dcgmGpuGrp_t groupId,
                                long long updateFreq,
                                double maxKeepAge,
                                int maxKeepSamples)
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || groupId != STATS_FIXTURE_GROUP || updateFreq != 250000 ||
        maxKeepAge != 2.25 || maxKeepSamples != 5) {
        return DCGM_ST_BADPARAM;
    }
    return statsFixtureResult(STATS_FIXTURE_PID_WATCH);
}

dcgmReturn_t dcgmGetPidInfo(dcgmHandle_t dcgmHandle, dcgmGpuGrp_t groupId, dcgmPidInfo_t *pidInfo)
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || groupId != STATS_FIXTURE_GROUP || pidInfo == NULL) {
        return DCGM_ST_BADPARAM;
    }

    dcgmPidInfo_v2 *legacy = (dcgmPidInfo_v2 *)pidInfo;
    if (legacy->version != dcgmPidInfo_version2 || legacy->pid == 0) {
        return DCGM_ST_BADPARAM;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_PID_INFO);
    if (status != DCGM_ST_OK) {
        return status;
    }

    legacy->numGpus = 2;
    dcgmPidSingleInfo_v1 *first = &legacy->gpus[0];
    first->gpuId = 2;
    first->energyConsumed = 12345;
    first->pcieRxBandwidth.average = 123;
    first->pcieTxBandwidth.average = 456;
    first->pcieReplays = 7;
    first->startTime = 1700000000123456LL;
    first->endTime = 0;
    first->processUtilization = (dcgmProcessUtilInfo_t){legacy->pid, 61.4, 37.4};
    first->smUtilization.average = 62;
    first->memoryUtilization.average = 38;
    first->eccSingleBit = 4;
    first->eccDoubleBit = 5;
    first->memoryClock.average = 1600;
    first->smClock.average = 1800;
    first->numXidCriticalErrors = 2;
    first->xidCriticalErrorsTs[0] = 1710000000000001LL;
    first->xidCriticalErrorsTs[1] = 1710000000000002LL;
    first->maxGpuMemoryUsed = 4096;
    first->powerViolationTime = 11;
    first->thermalViolationTime = 12;
    first->reliabilityViolationTime = 13;
    first->boardLimitViolationTime = 14;
    first->lowUtilizationTime = 15;
    first->syncBoostTime = 16;
    first->overallHealth = DCGM_HEALTH_RESULT_WARN;
    first->incidentCount = 1;
    first->systems[0].system = DCGM_HEALTH_WATCH_NVLINK;
    first->systems[0].health = DCGM_HEALTH_RESULT_FAIL;

    dcgmPidSingleInfo_v1 *second = &legacy->gpus[1];
    second->gpuId = 7;
    second->energyConsumed = DCGM_INT64_BLANK;
    second->startTime = 1700000010000000LL;
    second->endTime = 1700000020000000LL;
    second->smUtilization.average = 10;
    second->memoryUtilization.average = 20;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmProfGetSupportedMetricGroups(dcgmHandle_t dcgmHandle, dcgmProfGetMetricGroups_t *groups)
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || groups == NULL || groups->version != dcgmProfGetMetricGroups_version ||
        groups->gpuId != 9) {
        return DCGM_ST_BADPARAM;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_PROFILE_GROUPS);
    if (status != DCGM_ST_OK) {
        return status;
    }

    groups->numMetricGroups = 2;
    groups->metricGroups[0].majorId = 1;
    groups->metricGroups[0].minorId = 2;
    groups->metricGroups[0].numFieldIds = 2;
    groups->metricGroups[0].fieldIds[0] = 1001;
    groups->metricGroups[0].fieldIds[1] = 1003;
    groups->metricGroups[1].majorId = 3;
    groups->metricGroups[1].minorId = 4;
    groups->metricGroups[1].numFieldIds = 1;
    groups->metricGroups[1].fieldIds[0] = 1002;
    return DCGM_ST_OK;
}

dcgmReturn_t dcgmIntrospectGetHostengineMemoryUsage(dcgmHandle_t dcgmHandle,
                                                   dcgmIntrospectMemory_t *memory,
                                                   int waitIfNoData)
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || memory == NULL || memory->version != dcgmIntrospectMemory_version ||
        waitIfNoData != 1) {
        return DCGM_ST_BADPARAM;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_INTROSPECT_MEMORY);
    if (status == DCGM_ST_OK) {
        memory->bytesUsed = 10241;
    }
    return status;
}

dcgmReturn_t dcgmIntrospectGetHostengineCpuUtilization(dcgmHandle_t dcgmHandle,
                                                      dcgmIntrospectCpuUtil_t *cpu,
                                                      int waitIfNoData)
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || cpu == NULL || cpu->version != dcgmIntrospectCpuUtil_version ||
        waitIfNoData != 1) {
        return DCGM_ST_BADPARAM;
    }
    dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_INTROSPECT_CPU);
    if (status == DCGM_ST_OK) {
        cpu->total = 0.375;
        cpu->kernel = 0.125;
        cpu->user = 0.25;
    }
    return status;
}

dcgmReturn_t dcgmGetFieldSummary(dcgmHandle_t dcgmHandle, dcgmFieldSummaryRequest_t *request)
{
    if (dcgmHandle != STATS_FIXTURE_HANDLE || request == NULL || request->version != dcgmFieldSummaryRequest_version1) {
        return DCGM_ST_BADPARAM;
    }
    if (request->fieldId == DCGM_FI_DEV_POWER_USAGE) {
        if (request->entityGroupId != DCGM_FE_GPU || request->entityId != 9 ||
            request->summaryTypeMask != (DCGM_SUMMARY_MIN | DCGM_SUMMARY_MAX | DCGM_SUMMARY_AVG) ||
            request->startTime != 123456 || request->endTime != 234567) {
            return DCGM_ST_BADPARAM;
        }
        dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_FIELD_SUMMARY);
        if (status != DCGM_ST_OK) {
            return status;
        }
        request->response.fieldType = DCGM_FT_DOUBLE;
        request->response.summaryCount = 3;
        request->response.values[0].fp64 = 12.5;
        request->response.values[1].fp64 = 99.5;
        request->response.values[2].fp64 = 44.25;
        return DCGM_ST_OK;
    }

    if (request->fieldId == DCGM_FI_DEV_XID_ERRORS) {
        if (request->entityGroupId != DCGM_FE_GPU_I || request->entityId != 6 ||
            request->summaryTypeMask != (DCGM_SUMMARY_AVG | DCGM_SUMMARY_SUM | DCGM_SUMMARY_DIFF) ||
            request->startTime != 7654321 || request->endTime != 8765432) {
            return DCGM_ST_BADPARAM;
        }
        dcgmReturn_t status = statsFixtureResult(STATS_FIXTURE_FIELD_SUMMARY);
        if (status != DCGM_ST_OK) {
            return status;
        }
        request->response.fieldType = DCGM_FT_INT64;
        request->response.summaryCount = 3;
        request->response.values[0].i64 = 31;
        request->response.values[1].i64 = 90;
        request->response.values[2].i64 = 40;
        return DCGM_ST_OK;
    }

    return DCGM_ST_BADPARAM;
}

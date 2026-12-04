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

#include <stddef.h>

static int fieldsInitialized;

int DcgmFieldsInit(void)
{
    fieldsInitialized = 1;
    return 0;
}

int DcgmFieldsTerm(void)
{
    fieldsInitialized = 0;
    return 0;
}

dcgm_field_meta_p DcgmFieldGetById(unsigned short id)
{
    static const dcgm_field_meta_t temperature = {
        .fieldId = DCGM_FI_DEV_GPU_TEMP_CELSIUS,
        .fieldType = DCGM_FT_INT64,
        .size = sizeof(long long),
        .tag = "gpu_temp",
        .scope = DCGM_FS_ENTITY,
        .entityLevel = DCGM_FE_GPU,
    };
    static const dcgm_field_meta_t pciBusID = {
        .fieldId = DCGM_FI_DEV_PCI_BUS_ID,
        .fieldType = DCGM_FT_STRING,
        .tag = "pci_busid",
        .scope = DCGM_FS_ENTITY,
        .entityLevel = DCGM_FE_GPU,
    };
    static const dcgm_field_meta_t unavailable = {.fieldId = DCGM_FI_DEV_GPU_TEMP_MARGIN_CELSIUS};

    if (!fieldsInitialized)
        return NULL;
    switch (id) {
    case DCGM_FI_DEV_GPU_TEMP_CELSIUS:
        return &temperature;
    case DCGM_FI_DEV_PCI_BUS_ID:
        return &pciBusID;
    case DCGM_FI_DEV_GPU_TEMP_MARGIN_CELSIUS:
        return &unavailable;
    default:
        return NULL;
    }
}

const dcgm_error_meta_t *dcgmGetErrorMeta(dcgmError_t code)
{
    static const dcgm_error_meta_t pciReplay = {
        .errorId = DCGM_FR_PCI_REPLAY_RATE,
        .msgFormat = "GPU %u exceeds its PCIe replay threshold",
        .suggestion = "Check the PCIe link",
        .severity = DCGM_ERROR_MONITOR,
        .category = DCGM_FR_EC_HARDWARE_PCIE,
    };
    static const dcgm_error_meta_t ok = {
        .errorId = DCGM_FR_OK,
        .msgFormat = "The operation completed successfully.",
    };

    switch (code) {
    case DCGM_FR_PCI_REPLAY_RATE:
        return &pciReplay;
    case DCGM_FR_OK:
        return &ok;
    default:
        return NULL;
    }
}

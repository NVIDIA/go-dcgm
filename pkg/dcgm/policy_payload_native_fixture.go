//go:build linux && cgo && dcgm_native_fixture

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

package dcgm

/*
#include "dcgm_fields.h"
#include "dcgm_structs.h"

extern int violationNotify(dcgmPolicyCallbackResponse_t *response, uint64_t userData);

static int emitPolicyPayload(dcgmPolicyCondition_t condition, unsigned int payloadIndex, uint64_t registration)
{
	dcgmPolicyCallbackResponse_t response = {
		.version = dcgmPolicyCallbackResponse_version,
		.condition = condition,
		.gpuId = 2 + payloadIndex,
	};
	long long timestamp = (1700000000LL + payloadIndex) * 1000000LL;
	switch (condition) {
	case DCGM_POLICY_COND_DBE:
		response.val.dbe = (dcgmPolicyConditionDbe_t){
			.timestamp = timestamp, .location = DEVICE, .numerrors = 3,
		};
		break;
	case DCGM_POLICY_COND_PCI:
		response.val.pci = (dcgmPolicyConditionPci_t){.timestamp = timestamp, .counter = 49};
		break;
	case DCGM_POLICY_COND_MAX_PAGES_RETIRED:
		response.val.mpr = (dcgmPolicyConditionMpr_t){.timestamp = timestamp, .sbepages = 11, .dbepages = 4};
		break;
	case DCGM_POLICY_COND_THERMAL:
		response.val.thermal = (dcgmPolicyConditionThermal_t){.timestamp = timestamp, .thermalViolation = 106};
		break;
	case DCGM_POLICY_COND_POWER:
		response.val.power = (dcgmPolicyConditionPower_t){.timestamp = timestamp, .powerViolation = 287};
		break;
	case DCGM_POLICY_COND_NVLINK:
		response.val.nvlink = (dcgmPolicyConditionNvlink_t){
			.timestamp = timestamp, .fieldId = DCGM_FI_DEV_NVLINK_CRC_FLIT_ERROR_TOTAL, .counter = 76,
		};
		break;
	default:
		return -1;
	}
	return violationNotify(&response, registration);
}
*/
import "C"

func emitNativePolicyPayload(mask uint32, index int, registration uint64) int {
	return int(C.emitPolicyPayload(C.dcgmPolicyCondition_t(mask), C.uint(index), C.uint64_t(registration)))
}

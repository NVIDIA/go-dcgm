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

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNativePolicyCallbackDecodesUnionPayloads(t *testing.T) {
	original := policyCallbacks
	policyCallbacks = newPolicyDispatcher()
	t.Cleanup(func() { policyCallbacks = original })

	tests := []struct {
		condition PolicyCondition
		data      any
	}{
		{DbePolicy, DbePolicyCondition{Location: "Device", NumErrors: 3}},
		{PCIePolicy, PciPolicyCondition{ReplayCounter: 49}},
		{MaxRtPgPolicy, RetiredPagesPolicyCondition{SbePages: 11, DbePages: 4}},
		{ThermalPolicy, ThermalPolicyCondition{ThermalViolation: 106}},
		{PowerPolicy, PowerPolicyCondition{PowerViolation: 287}},
		{NvlinkPolicy, NvlinkPolicyCondition{FieldId: uint16(DCGM_FI_DEV_NVLINK_CRC_FLIT_ERROR_TOTAL), Counter: 76}},
	}

	for i, test := range tests {
		t.Run(string(test.condition), func(t *testing.T) {
			group := GroupHandle{handle: 31}
			mask, known := policyConditionMask(test.condition)
			require.True(t, known)
			subscription, violations, registration := policyCallbacks.addSubscription(group, mask, 1)
			t.Cleanup(func() { policyCallbacks.removeSubscription(subscription) })
			require.NotNil(t, registration)

			require.Zero(t, emitNativePolicyPayload(uint32(mask), i, registration.id))
			requirePolicyViolation(t, violations, PolicyViolation{
				GPU: uint(2 + i), Condition: test.condition, Timestamp: time.Unix(1_700_000_000+int64(i), 0), Data: test.data,
			})
		})
	}
}

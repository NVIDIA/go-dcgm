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

func TestHealthNativeStrictParametersSupportedSystemsAndUnhealthyResponse(t *testing.T) {
	setupConfigHealthNativeFixture(t)
	group := GroupHandle{handle: configHealthFixtureGroup}
	systems := DCGM_HEALTH_WATCH_PCIE | DCGM_HEALTH_WATCH_NVLINK

	require.NoError(t, HealthSetWithParamsStrict(group, systems, 1500*time.Millisecond, 17*time.Second+250*time.Millisecond))
	supported, err := HealthGetSupportedSystems()
	require.NoError(t, err)
	require.Equal(t, systems|DCGM_HEALTH_WATCH_MEM, supported)

	response, err := HealthCheck(group)
	require.NoError(t, err)
	require.Equal(t, HealthResponse{
		OverallHealth: DCGM_HEALTH_RESULT_FAIL,
		Incidents: []Incident{{
			System: DCGM_HEALTH_WATCH_PCIE,
			Health: DCGM_HEALTH_RESULT_FAIL,
			Error: DiagErrorDetail{
				Message: "fixture PCIe replay incident",
				Code:    DCGM_FR_PCI_REPLAY_RATE,
			},
			EntityInfo: GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 9},
		}},
	}, response)
	require.Equal(t, "huk", configHealthFixtureCallLog())
}

func TestHealthNativeFailuresStayTyped(t *testing.T) {
	setupConfigHealthNativeFixture(t)
	group := GroupHandle{handle: configHealthFixtureGroup}
	systems := DCGM_HEALTH_WATCH_PCIE | DCGM_HEALTH_WATCH_NVLINK
	setConfigHealthFixtureHealthSetResult(DCGM_ST_NOT_SUPPORTED)

	err := HealthSetWithParamsStrict(group, systems, 1500*time.Millisecond, 17*time.Second+250*time.Millisecond)
	var setErr *Error
	require.ErrorAs(t, err, &setErr)
	require.Equal(t, DCGM_ST_NOT_SUPPORTED, int(setErr.Code))
	require.ErrorContains(t, err, "error setting health watches")
	require.False(t, IsFeatureUnavailable(err))

	_, err = HealthCheck(GroupHandle{handle: configHealthHealthErrorGroup})
	var checkErr *Error
	require.ErrorAs(t, err, &checkErr)
	require.Equal(t, DCGM_ST_GENERIC_ERROR, int(checkErr.Code))
	require.Equal(t, "fixture native operation failed", checkErr.Error())
	require.Equal(t, "hk", configHealthFixtureCallLog())
}

func TestHealthNativeStrictDistinguishesUnavailableHostengine(t *testing.T) {
	setupConfigHealthNativeFixture(t)
	group := GroupHandle{handle: configHealthFixtureGroup}
	systems := DCGM_HEALTH_WATCH_PCIE | DCGM_HEALTH_WATCH_NVLINK
	setConfigHealthFixtureHealthSetResult(DCGM_ST_FUNCTION_NOT_FOUND)

	err := HealthSetWithParamsStrict(group, systems, 1500*time.Millisecond, 17*time.Second+250*time.Millisecond)
	var unavailable *FeatureUnavailableError
	require.ErrorAs(t, err, &unavailable)
	require.True(t, IsFeatureUnavailable(err))
	require.Equal(t, "dcgmHealthSet_v3", unavailable.Symbol)
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, DCGM_ST_FUNCTION_NOT_FOUND, int(native.Code))
	require.Equal(t, "h", configHealthFixtureCallLog())
}

func TestHealthNativeStrictRejectsMaskWiderThanNativeRequest(t *testing.T) {
	setupConfigHealthNativeFixture(t)

	err := HealthSetWithParamsStrict(
		GroupHandle{handle: configHealthFixtureGroup},
		HealthSystem(uint64(1)<<32),
		1500*time.Millisecond,
		17*time.Second,
	)
	var nativeErr *Error
	require.ErrorAs(t, err, &nativeErr)
	require.Equal(t, DCGM_ST_BADPARAM, int(nativeErr.Code))
	require.Empty(t, configHealthFixtureCallLog(), "an invalid 32-bit mask must not reach the native function")
}

const configHealthHealthErrorGroup = 74

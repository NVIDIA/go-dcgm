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

	"github.com/stretchr/testify/require"
)

const (
	configHealthFixtureHandle = 0x12345678
	configHealthFixtureGroup  = 73
)

func setupConfigHealthNativeFixture(t *testing.T) {
	t.Helper()
	setupLinkedNativeFixture(t, dcgmHandle{handle: configHealthFixtureHandle}, 1)
	resetConfigHealthFixture()
	t.Cleanup(resetConfigHealthFixture)
}

func TestConfigGetNativeV3PreservesValuesAndBlanks(t *testing.T) {
	setupConfigHealthNativeFixture(t)

	configs, err := ConfigGet(GroupHandle{handle: configHealthFixtureGroup}, ConfigCurrentState)
	require.NoError(t, err)
	require.Len(t, configs, 1)
	require.Equal(t, GPUConfig{
		GPU:           7,
		ECCMode:       uint32Pointer(0),
		ComputeMode:   nil,
		SyncBoost:     uint32Pointer(1),
		MemoryClockHz: int64Pointer(1200000000),
		SMClockHz:     nil,
		PowerLimit:    &ConfigPowerLimit{Type: ConfigPowerBudgetGroup, Watts: 350},
		WorkloadPowerProfiles: [PowerProfileMaskSize]*uint32{
			1: uint32Pointer(5),
		},
	}, configs[0])
	require.Equal(t, "clvgnd", configHealthFixtureCallLog())
	require.False(t, configHealthFixtureStatusLive(), "ConfigGet should destroy its native status handle")
}

func TestConfigGetNativeV2ConvertsMHzAndBlankValues(t *testing.T) {
	setupConfigHealthNativeFixture(t)
	setConfigHealthFixtureClientMinor(7)
	setConfigHealthFixtureConfigType(ConfigTargetState)

	configs, err := ConfigGet(GroupHandle{handle: configHealthFixtureGroup}, ConfigTargetState)
	require.NoError(t, err)
	require.Len(t, configs, 1)
	require.Equal(t, GPUConfig{
		GPU:           9,
		ECCMode:       uint32Pointer(1),
		ComputeMode:   nil,
		SyncBoost:     uint32Pointer(0),
		MemoryClockHz: int64Pointer(1800000000),
		SMClockHz:     nil,
		PowerLimit:    &ConfigPowerLimit{Type: ConfigPowerCapIndividual, Watts: 450},
		WorkloadPowerProfiles: [PowerProfileMaskSize]*uint32{
			0: uint32Pointer(3),
		},
	}, configs[0])
	require.Equal(t, "clvgnd", configHealthFixtureCallLog())
	require.False(t, configHealthFixtureStatusLive())
}

func TestConfigSetNativeV3SendsExactGroupSettings(t *testing.T) {
	setupConfigHealthNativeFixture(t)
	err := ConfigSet(GroupHandle{handle: configHealthFixtureGroup}, GPUConfig{
		ECCMode:       uint32Pointer(1),
		ComputeMode:   uint32Pointer(2),
		SyncBoost:     uint32Pointer(1),
		MemoryClockHz: int64Pointer(1200000000),
		SMClockHz:     int64Pointer(900000000),
		PowerLimit:    &ConfigPowerLimit{Type: ConfigPowerBudgetGroup, Watts: 250},
		WorkloadPowerProfiles: [PowerProfileMaskSize]*uint32{
			2: uint32Pointer(0xA5),
			7: uint32Pointer(0x40000000),
		},
	})
	require.NoError(t, err)
	require.Equal(t, "clvsnd", configHealthFixtureCallLog())
	require.False(t, configHealthFixtureStatusLive(), "ConfigSet should destroy its native status handle")
}

func TestConfigGetNativeReturnsPartialDataAndTypedStatusErrors(t *testing.T) {
	setupConfigHealthNativeFixture(t)
	setConfigHealthFixtureConfigGetResult(DCGM_ST_GENERIC_ERROR, 1)

	configs, err := ConfigGet(GroupHandle{handle: configHealthFixtureGroup}, ConfigCurrentState)
	require.Len(t, configs, 1, "populated configurations should survive a native operation error")
	require.Equal(t, uint(7), configs[0].GPU)
	var configErr *ConfigError
	require.ErrorAs(t, err, &configErr)
	require.Len(t, configErr.Fields, 1)
	require.Equal(t, uint(7), configErr.Fields[0].GPU)
	require.Equal(t, Short(DCGM_FI_DEV_POWER_MGMT_LIMIT), configErr.Fields[0].FieldID)
	var operationErr *Error
	require.ErrorAs(t, configErr.Cause, &operationErr)
	require.Equal(t, DCGM_ST_GENERIC_ERROR, int(operationErr.Code))
	var fieldErr *Error
	require.ErrorAs(t, configErr.Fields[0].Err, &fieldErr)
	require.Equal(t, DCGM_ST_NOT_SUPPORTED, int(fieldErr.Code))
	require.Equal(t, "clvgnpd", configHealthFixtureCallLog())
	require.False(t, configHealthFixtureStatusLive(), "status handle must be destroyed after typed native errors")
}

func TestConfigWorkloadProfileNativeSetAndRead(t *testing.T) {
	setupConfigHealthNativeFixture(t)
	mask := PowerProfileMask{1: 0x12, 4: 0x80000000}
	require.NoError(t, ConfigSetWorkloadPowerProfile(
		GroupHandle{handle: configHealthFixtureGroup}, WorkloadProfileOverwrite, mask))

	info, err := GetDeviceWorkloadPowerProfileInfo(9)
	require.NoError(t, err)
	require.Equal(t, WorkloadPowerProfileInfo{
		Profiles: []WorkloadPowerProfile{
			{ID: PowerProfileCompute, Priority: 3, ConflictingMask: PowerProfileMask{0: 0x8}},
			{ID: PowerProfileBalanced, Priority: 9, ConflictingMask: PowerProfileMask{1: 0x4}},
		},
		Supported: PowerProfileMask{0: 0x3, 1: 0x4},
		Requested: PowerProfileMask{0: 0x10, 1: 0x20},
		Enforced:  PowerProfileMask{0: 0x40, 1: 0x80},
	}, info)
	require.Equal(t, "wq", configHealthFixtureCallLog())
}

func uint32Pointer(value uint32) *uint32 { return &value }

func int64Pointer(value int64) *int64 { return &value }

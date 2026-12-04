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
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

const administrationFixtureHandle = 0x12345678

func requireAdministrationFixtureStatus(t *testing.T, err error, code int) {
	t.Helper()
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, code, int(native.Code))
}

func TestNativeAdministrationHostengine(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: administrationFixtureHandle}, 1)

	healthy, err := HostengineIsHealthy()
	require.NoError(t, err)
	require.False(t, healthy)
	require.NoError(t, HostengineSetLoggingSeverity(1, LoggingDebug))

	t.Setenv("DCGM_DIAG_REMOVED", "power")
	value, err := HostengineEnvironmentVariable("DCGM_DIAG_REMOVED")
	require.NoError(t, err)
	require.Equal(t, "power", value)

	require.NoError(t, os.Unsetenv("DCGM_DIAG_REMOVED"))
	value, err = HostengineEnvironmentVariable("DCGM_DIAG_REMOVED")
	require.Empty(t, value)
	requireAdministrationFixtureStatus(t, err, DCGM_ST_NOT_CONFIGURED)
}

func TestNativeAdministrationModules(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: administrationFixtureHandle}, 1)

	modules, err := ModuleGetStatuses()
	require.NoError(t, err)
	require.Equal(t, []ModuleStatus{{ModuleCore, ModuleLoaded}, {ModuleProfiling, ModuleNotLoaded}}, modules)

	name, err := ModuleIDToName(ModuleProfiling)
	require.NoError(t, err)
	require.Equal(t, "profiling", name)

	name, err = ModuleIDToName(ModuleIntrospect)
	require.Empty(t, name)
	requireAdministrationFixtureStatus(t, err, DCGM_ST_NOT_CONFIGURED)

	require.NoError(t, ModuleDenylist(ModuleProfiling))
	requireAdministrationFixtureStatus(t, ModuleDenylist(ModuleCore), DCGM_ST_IN_USE)
}

func TestNativeAdministrationGroupInventory(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: administrationFixtureHandle}, 1)

	groups, err := GroupGetAllIDs()
	require.NoError(t, err)
	require.Equal(t, []GroupHandle{{handle: 17}, {handle: 42}}, groups)

	power := FieldGroupInfo{
		Handle:   FieldHandle{handle: 58},
		Name:     "power",
		FieldIDs: []Short{DCGM_FI_DEV_BOARD_POWER_WATTS, DCGM_FI_DEV_GPU_TEMP_CELSIUS},
	}
	clocks := FieldGroupInfo{
		Handle:   FieldHandle{handle: 61},
		Name:     "clocks",
		FieldIDs: []Short{DCGM_FI_DEV_SM_CLOCK_HERTZ, DCGM_FI_DEV_MEMORY_CLOCK_HERTZ},
	}
	info, err := FieldGroupGetInfo(power.Handle)
	require.NoError(t, err)
	require.Equal(t, power, info)

	inventory, err := FieldGroupGetAll()
	require.NoError(t, err)
	require.Equal(t, []FieldGroupInfo{power, clocks}, inventory)

	info, err = FieldGroupGetInfo(FieldHandle{handle: 59})
	require.Equal(t, FieldGroupInfo{}, info)
	requireAdministrationFixtureStatus(t, err, DCGM_ST_NOT_CONFIGURED)
}

func TestNativeAdministrationSelectsTopology(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: administrationFixtureHandle}, 1)

	topology, err := GetGroupTopology(GroupHandle{handle: 42})
	require.NoError(t, err)
	require.Equal(t, GroupTopology{
		CPUAffinityMask: []uint64{0xf0, 1 << 32, 0, 0, 0, 0, 0, 0},
		NUMAOptimal:     true,
		SlowestPath:     0x8,
	}, topology)

	topology, err = GetGroupTopology(GroupHandle{handle: 59})
	require.Equal(t, GroupTopology{}, topology)
	requireAdministrationFixtureStatus(t, err, DCGM_ST_NOT_CONFIGURED)

	selected, err := SelectGPUsByTopology([]uint{63, 2, 11}, 2, TopologyIgnoreHealth)
	require.NoError(t, err)
	require.Equal(t, []uint{11, 63}, selected)

	selected, err = SelectGPUsByTopology([]uint{63, 2, 11}, 3, TopologyIgnoreHealth)
	require.Nil(t, selected)
	requireAdministrationFixtureStatus(t, err, DCGM_ST_NOT_SUPPORTED)

	chip, err := GetGPUChipArchitecture(11)
	require.NoError(t, err)
	require.Equal(t, ChipHopper, chip)
	chip, err = GetGPUChipArchitecture(2)
	require.Zero(t, chip)
	requireAdministrationFixtureStatus(t, err, DCGM_ST_NOT_CONFIGURED)
}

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
	nativeDiscoveryFixtureHandle     = 0x12345678
	nativeDiscoveryFailureHandle     = 0x12345679
	nativeDiscoveryUnsupportedHandle = 0x1234567a

	nativeCPUHierarchyVersion1 = uint(0x01000488)
	nativeCPUHierarchyVersion2 = uint(0x02000C88)
	nativeMIGHierarchyVersion2 = uint(0x02011F08)

	nativeNvLinkLinksPerGPU    = 36
	nativeNvLinkLinksPerSwitch = 256
)

func requireNativeDiscoveryError(t *testing.T, err error, code int, message string) {
	t.Helper()
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, code, int(native.Code))
	require.Equal(t, message, native.Error())
}

func TestNativeDeviceDiscovery(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: nativeDiscoveryFixtureHandle}, 1)

	count, err := GetAllDeviceCount()
	require.NoError(t, err)
	require.Equal(t, uint(3), count)

	supported, err := GetSupportedDevices()
	require.NoError(t, err)
	require.Equal(t, []uint{2, 11}, supported)

	gpus, err := GetEntityGroupEntities(FE_GPU)
	require.NoError(t, err)
	require.Equal(t, []uint{2, 7, 11}, gpus)

	switches, err := GetEntityGroupEntities(FE_SWITCH)
	require.NoError(t, err)
	require.Equal(t, []uint{4, 9}, switches)

	unsupported, err := GetEntityGroupEntities(FE_CPU_CORE)
	require.Nil(t, unsupported)
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_SUPPORTED), "fixture unexpected status")
	require.ErrorContains(t, err, "error getting entity count")

	handle = dcgmHandle{handle: nativeDiscoveryFailureHandle}
	failedCount, err := GetAllDeviceCount()
	require.Zero(t, failedCount)
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	require.ErrorContains(t, err, "error getting devices count")

	failedSupported, err := GetSupportedDevices()
	require.Nil(t, failedSupported)
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")

	failedEntities, err := GetEntityGroupEntities(FE_GPU)
	require.Nil(t, failedEntities)
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	require.ErrorContains(t, err, "error getting entity count")
}

func TestNativeDeviceInfoAttributes(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: nativeDiscoveryFixtureHandle}, 1)

	device, err := GetDeviceInfo(7)
	require.NoError(t, err)
	require.Equal(t, Device{
		GPU:           7,
		DCGMSupported: "No",
		UUID:          "GPU-DCGM-NATIVE-0007",
		Power:         425,
		PCI: PCIInfo{
			BusID:   "00000000:07:00.0",
			BAR1:    16384,
			FBTotal: 81920,
		},
		Identifiers: DeviceIdentifiers{
			Brand:               "NVIDIA",
			Model:               "Test Hopper",
			Serial:              "SN-0007",
			Vbios:               "96.00.A1.00.01",
			InforomImageVersion: "1.2.3",
			DriverVersion:       "555.42.02",
		},
	}, device)

	handle = dcgmHandle{handle: nativeDiscoveryFailureHandle}
	failedDevice, err := GetDeviceInfo(7)
	require.Equal(t, Device{}, failedDevice)
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
}

func TestNativeCPUHierarchyV1(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: nativeDiscoveryFixtureHandle}, 1)

	hierarchy, err := GetCPUHierarchy()
	require.NoError(t, err)
	require.Equal(t, nativeCPUHierarchyVersion1, hierarchy.Version)
	require.Equal(t, uint(2), hierarchy.NumCPUs)
	require.Equal(t, uint(5), hierarchy.CPUs[0].CPUID)
	require.Equal(t, uint(17), hierarchy.CPUs[1].CPUID)

	firstMasks := make([]uint64, MAX_CPU_CORE_BITMASK_COUNT)
	firstMasks[0] = 0x9000000000000001
	firstMasks[1] = 0x05060708090a0b0c
	firstMasks[len(firstMasks)-1] = 0x8000000000000001
	secondMasks := make([]uint64, MAX_CPU_CORE_BITMASK_COUNT)
	secondMasks[0] = 0x1122334455667788
	secondMasks[1] = 0x8877665544332211
	require.Equal(t, firstMasks, hierarchy.CPUs[0].OwnedCores)
	require.Equal(t, secondMasks, hierarchy.CPUs[1].OwnedCores)

	handle = dcgmHandle{handle: nativeDiscoveryFailureHandle}
	partial, err := GetCPUHierarchy()
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	require.ErrorContains(t, err, "error retrieving DCGM CPU hierarchy")
	require.Equal(t, nativeCPUHierarchyVersion1, partial.Version)
	require.Equal(t, uint(1), partial.NumCPUs)
	require.Equal(t, uint(99), partial.CPUs[0].CPUID)
	require.Equal(t, uint64(0x1234000000000001), partial.CPUs[0].OwnedCores[0])
}

func TestNativeCPUHierarchyV2(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: nativeDiscoveryFixtureHandle}, 1)

	hierarchy, err := GetCPUHierarchy_v2()
	require.NoError(t, err)
	require.Equal(t, nativeCPUHierarchyVersion2, hierarchy.Version)
	require.Equal(t, uint(2), hierarchy.NumCPUs)
	require.Equal(t, uint(23), hierarchy.CPUs[0].CPUID)
	require.Equal(t, "CPU-SERIAL-0023", hierarchy.CPUs[0].Serial)
	require.Equal(t, uint(31), hierarchy.CPUs[1].CPUID)
	require.Equal(t, "CPU-SERIAL-0031", hierarchy.CPUs[1].Serial)

	firstMasks := make([]uint64, MAX_CPU_CORE_BITMASK_COUNT)
	firstMasks[0] = 0x0102030405060708
	firstMasks[len(firstMasks)-1] = 0x1020304050607080
	secondMasks := make([]uint64, MAX_CPU_CORE_BITMASK_COUNT)
	secondMasks[0] = 0xfedcba9876543210
	secondMasks[1] = 0x0f1e2d3c4b5a6978
	require.Equal(t, firstMasks, hierarchy.CPUs[0].OwnedCores)
	require.Equal(t, secondMasks, hierarchy.CPUs[1].OwnedCores)

	handle = dcgmHandle{handle: nativeDiscoveryFailureHandle}
	partial, err := GetCPUHierarchy_v2()
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	require.ErrorContains(t, err, "error retrieving DCGM CPU hierarchy v2")
	require.Equal(t, nativeCPUHierarchyVersion2, partial.Version)
	require.Equal(t, uint(1), partial.NumCPUs)
	require.Equal(t, uint(88), partial.CPUs[0].CPUID)
	require.Equal(t, "CPU-PARTIAL-0088", partial.CPUs[0].Serial)
	require.Equal(t, uint64(0x8081828384858687), partial.CPUs[0].OwnedCores[0])
}

func TestNativeMIGHierarchy(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: nativeDiscoveryFixtureHandle}, 1)

	hierarchy, err := GetGPUInstanceHierarchy()
	require.NoError(t, err)
	require.Equal(t, nativeMIGHierarchyVersion2, hierarchy.Version)
	require.Equal(t, uint(4), hierarchy.Count)
	require.Equal(t, MigHierarchyInfo_v2{
		Entity: GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 4},
		Parent: GroupEntityPair{EntityGroupId: FE_NONE, EntityId: 0},
		Info: MigEntityInfo{
			GpuUuid: "GPU-UUID-004", NvmlGpuIndex: 4, NvmlInstanceId: uint(^uint32(0)),
			NvmlComputeInstanceId: uint(^uint32(0)), NvmlMigProfileId: uint(^uint32(0)), NvmlProfileSlices: 0,
		},
	}, hierarchy.EntityList[0])
	require.Equal(t, MigHierarchyInfo_v2{
		Entity: GroupEntityPair{EntityGroupId: FE_GPU_I, EntityId: 22},
		Parent: GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 4},
		Info: MigEntityInfo{
			GpuUuid: "GPU-UUID-004", NvmlGpuIndex: 4, NvmlInstanceId: 2,
			NvmlComputeInstanceId: uint(^uint32(0)), NvmlMigProfileId: 12, NvmlProfileSlices: 4,
		},
	}, hierarchy.EntityList[1])
	require.Equal(t, MigHierarchyInfo_v2{
		Entity: GroupEntityPair{EntityGroupId: FE_GPU_CI, EntityId: 23},
		Parent: GroupEntityPair{EntityGroupId: FE_GPU_I, EntityId: 22},
		Info: MigEntityInfo{
			GpuUuid: "GPU-UUID-004", NvmlGpuIndex: 4, NvmlInstanceId: 2,
			NvmlComputeInstanceId: 7, NvmlMigProfileId: 31, NvmlProfileSlices: 4,
		},
	}, hierarchy.EntityList[2])
	require.Equal(t, MigHierarchyInfo_v2{
		Entity: GroupEntityPair{EntityGroupId: FE_GPU_I, EntityId: 41},
		Parent: GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 11},
		Info: MigEntityInfo{
			GpuUuid: "GPU-UUID-011", NvmlGpuIndex: 11, NvmlInstanceId: 3,
			NvmlComputeInstanceId: uint(^uint32(0)), NvmlMigProfileId: 18, NvmlProfileSlices: 7,
		},
	}, hierarchy.EntityList[3])

	handle = dcgmHandle{handle: nativeDiscoveryFailureHandle}
	partial, err := GetGPUInstanceHierarchy()
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	require.ErrorContains(t, err, "error retrieving DCGM MIG hierarchy")
	require.Equal(t, nativeMIGHierarchyVersion2, partial.Version)
	require.Equal(t, uint(1), partial.Count)
	require.Equal(t, GroupEntityPair{EntityGroupId: FE_GPU_I, EntityId: 42}, partial.EntityList[0].Entity)
	require.Equal(t, GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 11}, partial.EntityList[0].Parent)
	require.Equal(t, "GPU-UUID-PARTIAL", partial.EntityList[0].Info.GpuUuid)
	require.Equal(t, uint(18), partial.EntityList[0].Info.NvmlMigProfileId)
	require.Equal(t, uint(7), partial.EntityList[0].Info.NvmlProfileSlices)
}

func TestNativeDeviceTopology(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: nativeDiscoveryFixtureHandle}, 1)

	links, err := GetDeviceTopology(14)
	require.NoError(t, err)
	require.Equal(t, []P2PLink{
		{GPU: 7, BusID: "00000000:83:00.0", Link: TwoNVLINKLinks},
		{GPU: 11, BusID: "00000000:c1:00.0", Link: P2PLinkHostBridge},
	}, links)

	empty, err := GetDeviceTopology(16)
	require.NoError(t, err)
	require.Empty(t, empty)

	missingIDs, err := GetDeviceTopology(12)
	require.Nil(t, missingIDs)
	require.ErrorContains(t, err, "get peer GPU bus IDs")
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")

	handle = dcgmHandle{handle: nativeDiscoveryUnsupportedHandle}
	unsupported, err := GetDeviceTopology(14)
	require.Nil(t, unsupported)
	require.NoError(t, err)

	handle = dcgmHandle{handle: nativeDiscoveryFailureHandle}
	failedLinks, err := GetDeviceTopology(14)
	require.Nil(t, failedLinks)
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
}

func TestNativeNvLinkLinkStatus(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: nativeDiscoveryFixtureHandle}, 1)

	links, err := GetNvLinkLinkStatus()
	require.NoError(t, err)
	require.Len(t, links, 2*nativeNvLinkLinksPerGPU+nativeNvLinkLinksPerSwitch)

	for index := range nativeNvLinkLinksPerGPU {
		require.Equal(t, NvLinkStatus{
			ParentId: 5, ParentType: FE_GPU, State: Link_State(index % 4), Index: uint(index),
		}, links[index])
		secondGPUIndex := nativeNvLinkLinksPerGPU + index
		require.Equal(t, NvLinkStatus{
			ParentId: 14, ParentType: FE_GPU, State: Link_State((index + 1) % 4), Index: uint(index),
		}, links[secondGPUIndex])
	}

	switchOffset := 2 * nativeNvLinkLinksPerGPU
	for index := range nativeNvLinkLinksPerSwitch {
		require.Equal(t, NvLinkStatus{
			ParentId: 3, ParentType: FE_SWITCH, State: Link_State((index + 2) % 4), Index: uint(index),
		}, links[switchOffset+index])
	}

	handle = dcgmHandle{handle: nativeDiscoveryUnsupportedHandle}
	unsupported, err := GetNvLinkLinkStatus()
	require.Nil(t, unsupported)
	require.NoError(t, err)

	handle = dcgmHandle{handle: nativeDiscoveryFailureHandle}
	failedLinks, err := GetNvLinkLinkStatus()
	require.Nil(t, failedLinks)
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
}

func TestNativeNvLinkP2PStatus(t *testing.T) {
	setupLinkedNativeFixture(t, dcgmHandle{handle: nativeDiscoveryFixtureHandle}, 1)

	status, err := GetNvLinkP2PStatus()
	require.NoError(t, err)
	require.Equal(t, uint(2), status.numGpus)
	require.Equal(t, [][]Link_State{
		{Link_State(0), Link_State(4)},
		{Link_State(2), Link_State(3)},
	}, status.Gpus)

	handle = dcgmHandle{handle: nativeDiscoveryUnsupportedHandle}
	unsupported, err := GetNvLinkP2PStatus()
	require.NoError(t, err)
	require.Equal(t, NvLinkP2PStatus{}, unsupported)

	handle = dcgmHandle{handle: nativeDiscoveryFailureHandle}
	failed, err := GetNvLinkP2PStatus()
	requireNativeDiscoveryError(t, err, int(DCGM_ST_NOT_CONFIGURED), "fixture group not found")
	require.Equal(t, NvLinkP2PStatus{}, failed)
}

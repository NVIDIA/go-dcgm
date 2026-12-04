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
#include "dcgm_agent.h"
#include "dcgm_structs.h"
#include "testdata/stats_native_fixture.h"
*/
import "C"

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	statsFixtureJobWatch = iota + 1
	statsFixtureJobStart
	statsFixtureJobStop
	statsFixtureJobRemove
	statsFixtureJobRemoveAll
	statsFixtureJobStats
	statsFixturePIDWatch
	statsFixturePIDInfo
	statsFixtureProfileGroups
	statsFixtureIntrospectMemory
	statsFixtureIntrospectCPU
	statsFixtureFieldSummary
)

const statsFixtureHandle uintptr = 0x24681357

func TestNativeJobStatisticsCalls(t *testing.T) {
	withNativeStatsHandle(t, func() {
		group := GroupHandle{handle: 43}
		require.NoError(t, WatchJobFields(group, 1250*time.Microsecond, 1500*time.Millisecond, 7))
		require.NoError(t, JobStart(group, "stats-job"))

		info, err := JobGetStats("stats-job")
		require.NoError(t, err)
		require.Equal(t, uint(99), info.Summary.GPU)
		require.Equal(t, int64(17000), info.Summary.EnergyConsumed)
		require.Equal(t, JobFloat64Summary{Min: 10.25, Max: 20.5, Average: 15.75}, info.Summary.PowerUsage)
		require.Equal(t, JobInt64Summary{Min: 100, Max: 200, Average: 150}, info.Summary.PCIeRxBandwidth)
		require.Equal(t, int64(1700000000000000), info.Summary.StartTime)
		require.Equal(t, int64(1700000100000000), info.Summary.EndTime)
		require.Equal(t, HealthResult(10), info.Summary.OverallHealth)

		require.Len(t, info.GPUs, 2)
		gpu := info.GPUs[0]
		require.Equal(t, uint(3), gpu.GPU)
		require.Equal(t, int64(17001), gpu.EnergyConsumed)
		require.Equal(t, JobInt32Summary{Min: 11, Max: 91, Average: 51}, gpu.SMUtilization)
		require.Equal(t, []int64{1700000050000001, 1700000050000101}, gpu.XIDTimestamps)
		require.Equal(t, []JobProcessStats{{PID: 1001, SMUtilization: 26.25, MemoryUtilization: 51.5}}, gpu.ComputeProcesses)
		require.Equal(t, []JobProcessStats{{PID: 2001, SMUtilization: 13.5, MemoryUtilization: 38.75}}, gpu.GraphicsProcesses)
		require.Equal(t, int64(123457), gpu.MaxGPUMemoryUsed)
		require.Equal(t, []int64{102, 103, 104, 105, 106, 107}, []int64{
			gpu.PowerViolationTime, gpu.ThermalViolationTime, gpu.ReliabilityViolationTime,
			gpu.BoardLimitViolationTime, gpu.LowUtilizationTime, gpu.SyncBoostTime,
		})
		require.Equal(t, []JobHealthIncident{{System: DCGM_HEALTH_WATCH_PCIE, Health: HealthResult(20)}}, gpu.HealthIncidents)
		require.Equal(t, uint(8), info.GPUs[1].GPU)

		info.GPUs[0].XIDTimestamps[0] = 0
		info.GPUs[0].ComputeProcesses[0].PID = 0
		again, err := JobGetStats("stats-job")
		require.NoError(t, err)
		require.Equal(t, int64(1700000050000001), again.GPUs[0].XIDTimestamps[0])
		require.Equal(t, uint(1001), again.GPUs[0].ComputeProcesses[0].PID)

		setStatsFixtureFailure(statsFixtureJobStats, C.DCGM_ST_NOT_CONFIGURED)
		failed, err := JobGetStats("stats-job")
		require.Zero(t, failed)
		requireNativeStatsError(t, err, C.DCGM_ST_NOT_CONFIGURED)
		C.statsNativeFixtureClearFailure()

		require.NoError(t, JobStop("stats-job"))
		stopped, err := JobGetStats("stats-job")
		require.NoError(t, err)
		require.Equal(t, int64(1700000100000001), stopped.GPUs[0].EndTime)
		require.NoError(t, JobRemove("stats-job"))
		require.NoError(t, JobStart(group, "stats-job"))
		require.NoError(t, JobRemoveAll())

		for operation, want := range map[int]uint32{
			statsFixtureJobWatch:     1,
			statsFixtureJobStart:     2,
			statsFixtureJobStop:      1,
			statsFixtureJobRemove:    1,
			statsFixtureJobRemoveAll: 1,
			statsFixtureJobStats:     4,
		} {
			require.Equal(t, want, uint32(C.statsNativeFixtureCallCount(C.int(operation))))
		}
	})
}

func TestNativePIDStatisticsCalls(t *testing.T) {
	withNativeStatsHandle(t, func() {
		adapter := cgoAdapter{}
		group := GroupHandle{handle: 43}
		require.NoError(t, adapter.watchPidFieldsNative(group, 250*time.Millisecond, 2250*time.Millisecond, 5))

		pid := uint(os.Getpid())
		info, err := getProcessInfo(group, pid)
		require.NoError(t, err)
		require.Len(t, info, 2)
		nameBytes, err := os.ReadFile("/proc/self/comm")
		require.NoError(t, err)
		name := strings.TrimSuffix(string(nameBytes), "\n")
		require.NotEmpty(t, name)
		first := info[0]
		require.Equal(t, uint(2), first.GPU)
		require.Equal(t, pid, first.PID)
		require.Equal(t, name, first.Name)
		require.Equal(t, Time(1700000000), first.ProcessUtilization.StartTime)
		require.Equal(t, Time(0), first.ProcessUtilization.EndTime)
		require.NotNil(t, first.ProcessUtilization.EnergyConsumed)
		require.Equal(t, uint64(12), *first.ProcessUtilization.EnergyConsumed)
		require.NotNil(t, first.ProcessUtilization.SmUtil)
		require.Equal(t, 61.0, *first.ProcessUtilization.SmUtil)
		require.NotNil(t, first.ProcessUtilization.MemUtil)
		require.Equal(t, 37.0, *first.ProcessUtilization.MemUtil)
		require.Equal(t, PCIThroughputInfo{Rx: 123, Tx: 456, Replays: 7}, first.PCI.Throughput)
		require.Equal(t, int64(4096), first.Memory.GlobalUsed)
		require.Equal(t, int64(62), first.GpuUtilization.GPU)
		require.Equal(t, int64(38), first.GpuUtilization.Memory)
		require.NotEqual(t, int64(*first.ProcessUtilization.MemUtil), first.GpuUtilization.Memory)
		require.Equal(t, int64(1800), first.Clocks.Cores)
		require.Equal(t, int64(1600), first.Clocks.Memory)
		require.Equal(t, []uint64{1710000000000001, 1710000000000002}, first.XIDErrors.Timestamp)
		require.Equal(t, 2, first.XIDErrors.NumErrors)
		require.Equal(t, uint(7), info[1].GPU)
		require.NotNil(t, info[1].ProcessUtilization.EnergyConsumed)
		require.Zero(t, *info[1].ProcessUtilization.EnergyConsumed)

		setStatsFixtureFailure(statsFixturePIDInfo, C.DCGM_ST_NO_DATA)
		failed, err := getProcessInfo(group, pid)
		require.Nil(t, failed)
		requireNativeStatsError(t, err, C.DCGM_ST_NO_DATA)
	})
}

func TestNativeProfileMetricGroups(t *testing.T) {
	withNativeStatsHandle(t, func() {
		groups, err := getSupportedMetricGroups(9)
		require.NoError(t, err)
		require.Equal(t, []MetricGroup{
			{Major: 1, Minor: 2, FieldIds: []uint{1001, 1003}},
			{Major: 3, Minor: 4, FieldIds: []uint{1002}},
		}, groups)

		setStatsFixtureFailure(statsFixtureProfileGroups, C.DCGM_ST_NOT_SUPPORTED)
		groups, err = getSupportedMetricGroups(9)
		require.Nil(t, groups)
		requireNativeStatsError(t, err, C.DCGM_ST_NOT_SUPPORTED)
	})
}

func TestNativeHostengineIntrospection(t *testing.T) {
	withNativeStatsHandle(t, func() {
		status, err := introspect()
		require.NoError(t, err)
		require.Equal(t, Status{Memory: 10, CPU: 37.5}, status)
		require.Equal(t, uint(1), uint(C.statsNativeFixtureCallCount(C.int(statsFixtureIntrospectMemory))))
		require.Equal(t, uint(1), uint(C.statsNativeFixtureCallCount(C.int(statsFixtureIntrospectCPU))))

		C.statsNativeFixtureReset()
		setStatsFixtureFailure(statsFixtureIntrospectMemory, C.DCGM_ST_NO_DATA)
		status, err = introspect()
		require.Zero(t, status)
		requireNativeStatsError(t, err, C.DCGM_ST_NO_DATA)
		require.Zero(t, C.statsNativeFixtureCallCount(C.int(statsFixtureIntrospectCPU)))

		C.statsNativeFixtureReset()
		setStatsFixtureFailure(statsFixtureIntrospectCPU, C.DCGM_ST_NOT_CONFIGURED)
		status, err = introspect()
		require.Zero(t, status)
		requireNativeStatsError(t, err, C.DCGM_ST_NOT_CONFIGURED)
	})
}

func TestNativeFieldSummaryRequestsAndValues(t *testing.T) {
	withNativeStatsHandle(t, func() {
		floating, err := GetFieldSummary(9, DCGM_FI_DEV_POWER_USAGE,
			DCGM_SUMMARY_MIN|DCGM_SUMMARY_MAX|DCGM_SUMMARY_AVG, 123456, 234567)
		require.NoError(t, err)
		require.Equal(t, uint(DCGM_FT_DOUBLE), floating.FieldType)
		require.Equal(t, map[FieldSummaryType]float64{
			DCGM_SUMMARY_MIN: 12.5,
			DCGM_SUMMARY_MAX: 99.5,
			DCGM_SUMMARY_AVG: 44.25,
		}, floating.Float64Values)
		require.Nil(t, floating.Int64Values)

		integer, err := EntityGetFieldSummary(FE_GPU_I, 6, DCGM_FI_DEV_XID_ERRORS,
			DCGM_SUMMARY_AVG|DCGM_SUMMARY_SUM|DCGM_SUMMARY_DIFF, 7654321, 8765432)
		require.NoError(t, err)
		require.Equal(t, uint(DCGM_FT_INT64), integer.FieldType)
		require.Equal(t, map[FieldSummaryType]int64{
			DCGM_SUMMARY_AVG:  31,
			DCGM_SUMMARY_SUM:  90,
			DCGM_SUMMARY_DIFF: 40,
		}, integer.Int64Values)
		require.Nil(t, integer.Float64Values)

		setStatsFixtureFailure(statsFixtureFieldSummary, C.DCGM_ST_NO_DATA)
		failed, err := EntityGetFieldSummary(FE_GPU_I, 6, DCGM_FI_DEV_XID_ERRORS,
			DCGM_SUMMARY_AVG|DCGM_SUMMARY_SUM|DCGM_SUMMARY_DIFF, 7654321, 8765432)
		require.Zero(t, failed)
		requireNativeStatsError(t, err, C.DCGM_ST_NO_DATA)
	})
}

func withNativeStatsHandle(t *testing.T, run func()) {
	t.Helper()
	setupLinkedNativeFixture(t, dcgmHandle{handle: C.dcgmHandle_t(statsFixtureHandle)}, 1)
	C.statsNativeFixtureReset()
	t.Cleanup(func() { C.statsNativeFixtureReset() })
	run()
}

func setStatsFixtureFailure(operation int, status C.dcgmReturn_t) {
	C.statsNativeFixtureSetFailure(C.int(operation), C.int(status))
}

func requireNativeStatsError(t *testing.T, err error, code C.dcgmReturn_t) {
	t.Helper()
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, int(code), int(native.Code))
}

func TestNativeStatsFixtureResetDoesNotRetainFailure(t *testing.T) {
	withNativeStatsHandle(t, func() {
		setStatsFixtureFailure(statsFixtureJobWatch, C.DCGM_ST_NOT_CONFIGURED)
		require.Error(t, WatchJobFields(GroupHandle{handle: 43}, 1250*time.Microsecond, 1500*time.Millisecond, 7))
		C.statsNativeFixtureReset()
		require.NoError(t, WatchJobFields(GroupHandle{handle: 43}, 1250*time.Microsecond, 1500*time.Millisecond, 7))
		require.Equal(t, uint(1), uint(C.statsNativeFixtureCallCount(C.int(statsFixtureJobWatch))))
	})
}

func TestNativeProfileRejectsUnexpectedGPUSelector(t *testing.T) {
	withNativeStatsHandle(t, func() {
		groups, err := getSupportedMetricGroups(uint(^uint32(0)))
		require.Nil(t, groups)
		requireNativeStatsError(t, err, C.DCGM_ST_BADPARAM)
	})
}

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
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	diagnosticNativeFixtureHandle = 0x12345678
	diagnosticNativeFixtureGroup  = 73
)

func setupDiagnosticNativeFixture(t *testing.T) {
	t.Helper()

	setupLinkedNativeFixture(t, dcgmHandle{handle: diagnosticNativeFixtureHandle}, 1)

	// Diagnostics query the client version through dcgmVersionInfo.
	resetConfigHealthFixture()
	t.Cleanup(resetConfigHealthFixture)
	resetDiagnosticFixture()
	t.Cleanup(resetDiagnosticFixture)
}

func TestRunMultiNodeDiagnosticNativeV2MapsResponse(t *testing.T) {
	setupDiagnosticNativeFixture(t)

	got, err := RunMultiNodeDiagnostic(context.Background(), fixtureMultiNodeDiagnosticRequest())
	require.NoError(t, err)
	require.Equal(t, expectedMultiNodeDiagnosticResults(), got)
	require.NotEqual(t, got.Results, got.Tests[0].Results, "per-test result indices define an order different from the global results")
	require.Equal(t, "M", diagnosticFixtureCallLog())
}

func TestRunMultiNodeDiagnosticNativeStatusIsDistinctFromRequestMismatch(t *testing.T) {
	setupDiagnosticNativeFixture(t)

	request := fixtureMultiNodeDiagnosticRequest()
	request.TestName = "unexpected-test"
	got, err := RunMultiNodeDiagnostic(context.Background(), request)
	require.Equal(t, MultiNodeDiagnosticResults{}, got)
	var mismatch *Error
	require.ErrorAs(t, err, &mismatch)
	require.Equal(t, DCGM_ST_BADPARAM, int(mismatch.Code))
	require.Equal(t, "fixture request mismatch", mismatch.Error())
	require.Equal(t, "M", diagnosticFixtureCallLog())

	resetDiagnosticFixture()
	setDiagnosticFixtureMultiNodeResult(DCGM_ST_NOT_SUPPORTED)
	got, err = RunMultiNodeDiagnostic(context.Background(), fixtureMultiNodeDiagnosticRequest())
	require.Equal(t, MultiNodeDiagnosticResults{}, got)
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, DCGM_ST_NOT_SUPPORTED, int(native.Code))
	require.Equal(t, "fixture unexpected status", native.Error())
	require.Equal(t, "M", diagnosticFixtureCallLog())
}

func TestRunMultiNodeDiagnosticNativeCancellationStopsAndWaits(t *testing.T) {
	setupDiagnosticNativeFixture(t)
	setDiagnosticFixtureMultiNodeBlocked(true)
	setDiagnosticFixtureMultiNodeHoldAfterStop(true)
	ctx, cancel := context.WithCancel(context.Background())
	completed := make(chan struct {
		results MultiNodeDiagnosticResults
		err     error
	}, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		results, err := RunMultiNodeDiagnostic(ctx, fixtureMultiNodeDiagnosticRequest())
		completed <- struct {
			results MultiNodeDiagnosticResults
			err     error
		}{results: results, err: err}
	}()
	t.Cleanup(func() {
		cancel()
		setDiagnosticFixtureMultiNodeHoldAfterStop(false)
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("multi-node diagnostic call did not finish during cleanup")
		}
		if diagnosticFixtureMultiNodeStarted() && !waitForDiagnosticFixtureRunFinish(5*time.Second) {
			t.Error("native multi-node diagnostic did not finish during cleanup")
		}
	})

	require.Eventually(t, diagnosticFixtureMultiNodeStarted, 2*time.Second, time.Millisecond)
	cancel()
	require.Eventually(t, diagnosticFixtureMultiNodeStopObserved, 2*time.Second, time.Millisecond)
	select {
	case result := <-completed:
		t.Fatalf("wrapper returned before the held native call finished: results=%+v err=%v", result.results, result.err)
	case <-time.After(25 * time.Millisecond):
	}
	require.Equal(t, "MS", diagnosticFixtureCallLog(), "native run should still be held after the stop request")
	setDiagnosticFixtureMultiNodeHoldAfterStop(false)
	select {
	case result := <-completed:
		require.Equal(t, MultiNodeDiagnosticResults{}, result.results)
		require.ErrorIs(t, result.err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("canceled multi-node diagnostic did not return after native release")
	}
	<-finished
	require.Equal(t, "MSR", diagnosticFixtureCallLog(), "stop should reach DCGM before the active run returns")
}

func waitForDiagnosticFixtureRunFinish(timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()

	for !diagnosticFixtureMultiNodeFinished() {
		select {
		case <-ticker.C:
		case <-timer.C:
			return false
		}
	}
	return true
}

func TestActionValidateNativeV11MapsResponse(t *testing.T) {
	setupDiagnosticNativeFixture(t)

	group := GroupHandle{handle: diagnosticNativeFixtureGroup}
	got, err := ActionValidate(DiagnosticRequest{
		Level: DiagMedium,
		Group: &group,
		TestNames: []string{
			"fixture_pcie",
			"software",
		},
		TestParameters: []string{
			"fixture_pcie.duration=20",
			"software.mode=fast",
		},
		Timeout:         45 * time.Second,
		EnableHeartbeat: true,
	})
	require.NoError(t, err)
	require.Equal(t, expectedDiagnosticResults(), got)
	require.Equal(t, "HA", diagnosticFixtureCallLog())
	require.Equal(t, "v", configHealthFixtureCallLog(), "client version discovery should use the shared native fixture")
}

func TestActionValidateNativePreservesResultsWithTypedError(t *testing.T) {
	setupDiagnosticNativeFixture(t)
	setDiagnosticFixtureActionResult(DCGM_ST_GENERIC_ERROR)
	group := GroupHandle{handle: diagnosticNativeFixtureGroup}

	got, err := ActionValidate(DiagnosticRequest{
		Level:           DiagMedium,
		Group:           &group,
		TestNames:       []string{"fixture_pcie", "software"},
		TestParameters:  []string{"fixture_pcie.duration=20", "software.mode=fast"},
		Timeout:         45 * time.Second,
		EnableHeartbeat: true,
	})
	require.Equal(t, expectedDiagnosticResults(), got, "the native response remains available alongside its error")
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, DCGM_ST_GENERIC_ERROR, int(native.Code))
	require.Equal(t, "fixture native operation failed", native.Error())
	require.Equal(t, "HA", diagnosticFixtureCallLog())
	require.Equal(t, "v", configHealthFixtureCallLog(), "client version discovery should use the shared native fixture")
}

func TestRunDiagNativeSelectsVersionedAndLevelCalls(t *testing.T) {
	setupDiagnosticNativeFixture(t)
	group := GroupHandle{handle: diagnosticNativeFixtureGroup}

	got, err := RunDiag(DiagLong, group)
	require.NoError(t, err)
	require.Equal(t, expectedDiagnosticResults(), got)
	require.Equal(t, "HA", diagnosticFixtureCallLog(), "a 4.8 client uses request v11 with a 4.7.1 hostengine")
	require.Equal(t, "v", configHealthFixtureCallLog(), "client version discovery should use the shared native fixture")

	resetDiagnosticFixture()
	resetConfigHealthFixture()
	setDiagnosticFixtureHostVersion(8, 0)
	got, err = RunDiag(DiagExtended, group)
	require.NoError(t, err)
	require.Equal(t, expectedDiagnosticResults(), got)
	require.Equal(t, "HL", diagnosticFixtureCallLog(), "other host versions use the level-based call")
	require.Equal(t, "v", configHealthFixtureCallLog(), "client version discovery should use the shared native fixture")
}

func TestRunDiagNativeLevelFailureRetainsTypedStatus(t *testing.T) {
	setupDiagnosticNativeFixture(t)
	setDiagnosticFixtureHostVersion(8, 0)
	setDiagnosticFixtureLevelResult(DCGM_ST_NOT_SUPPORTED)

	got, err := RunDiag(DiagExtended, GroupHandle{handle: diagnosticNativeFixtureGroup})
	require.Equal(t, DiagResults{}, got)
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, DCGM_ST_NOT_SUPPORTED, int(native.Code))
	require.Equal(t, "fixture unexpected status", native.Error())
	require.Equal(t, "HL", diagnosticFixtureCallLog())
	require.Equal(t, "v", configHealthFixtureCallLog(), "client version discovery should use the shared native fixture")
}

func TestDiagnosticControlsNativeDispatchAndTypedError(t *testing.T) {
	setupDiagnosticNativeFixture(t)

	require.NoError(t, StopDiag())
	require.NoError(t, DiagSendHeartbeat())
	require.NoError(t, ProfPause())
	require.NoError(t, ProfResume())
	require.Equal(t, "DBPR", diagnosticFixtureCallLog())

	resetDiagnosticFixture()
	setDiagnosticFixturePauseResult(DCGM_ST_GENERIC_ERROR)
	err := ProfPause()
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, DCGM_ST_GENERIC_ERROR, int(native.Code))
	require.Equal(t, "fixture native operation failed", native.Error())
	require.Equal(t, "P", diagnosticFixtureCallLog())
}

func fixtureMultiNodeDiagnosticRequest() MultiNodeDiagnosticRequest {
	return MultiNodeDiagnosticRequest{
		Hosts: []MultiNodeDiagnosticHost{
			{Address: "node-a"},
			{Address: "node-b"},
		},
		TestName:       "mnubergemm",
		TestParameters: []string{"mnubergemm.time_to_run=60"},
	}
}

func expectedMultiNodeDiagnosticResults() MultiNodeDiagnosticResults {
	entities := []MultiNodeDiagnosticEntity{
		{
			Entity:       GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 7},
			HostID:       0,
			SerialNumber: "SERIAL-A",
			SKUDeviceID:  "SKU-A",
		},
		{
			Entity:       GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 19},
			HostID:       1,
			SerialNumber: "SERIAL-B",
			SKUDeviceID:  "SKU-B",
		},
	}
	errors := []MultiNodeDiagnosticError{{
		Entity:   GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 19},
		HostID:   1,
		TestID:   0,
		Code:     42,
		Category: DCGM_FR_EC_HARDWARE_PCIE,
		Severity: DCGM_ERROR_ISOLATE,
		Message:  "fixture PCIe diagnostic error",
	}}
	infos := []MultiNodeDiagnosticInfo{{
		Entity:  GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 7},
		HostID:  0,
		TestID:  0,
		Message: "fixture diagnostic info",
	}}
	results := []MultiNodeDiagnosticEntityResult{
		{Entity: GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 7}, Status: "pass", HostID: 0, TestID: 0},
		{Entity: GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 19}, Status: "fail", HostID: 1, TestID: 0},
	}

	return MultiNodeDiagnosticResults{
		Hosts: []MultiNodeDiagnosticHostResult{
			{Hostname: "node-a", DCGMVersion: "4.8.0-a", DriverVersion: "driver-a", EntityIndices: []uint{0}},
			{Hostname: "node-b", DCGMVersion: "4.7.1-b", DriverVersion: "driver-b", EntityIndices: []uint{1}},
		},
		Entities: entities,
		Tests: []MultiNodeDiagnosticTest{{
			Name:       "mnubergemm",
			PluginName: "fixture-mn-plugin",
			Status:     "warn",
			Errors:     errors,
			Info:       infos,
			Results:    []MultiNodeDiagnosticEntityResult{results[1], results[0]},
		}},
		Errors:  errors,
		Info:    infos,
		Results: results,
	}
}

func expectedDiagnosticResults() DiagResults {
	entity := GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 9}
	perGPUError := DiagError{
		Entity:   entity,
		Code:     81,
		Category: DCGM_FR_EC_HARDWARE_PCIE,
		Severity: DCGM_ERROR_ISOLATE,
		Message:  "fixture per-GPU diagnostic error",
	}
	info := DiagInfo{Entity: entity, Message: "fixture diagnostic info"}
	result := DiagEntityResult{Entity: entity, Status: "fail"}

	return DiagResults{
		Software: []DiagResult{{
			Status:       "fail",
			TestName:     "fixture_pcie",
			TestOutput:   "fixture diagnostic info",
			ErrorCode:    81,
			ErrorMessage: "fixture per-GPU diagnostic error",
			SerialNumber: "DIAG-SERIAL-9",
			EntityID:     9,
		}},
		DCGMVersion:   "4.8.0-fx",
		DriverVersion: "570.42-fixture",
		Categories:    []string{"Hardware"},
		Entities: []DiagEntity{{
			Entity:       entity,
			SerialNumber: "DIAG-SERIAL-9",
			SKUDeviceID:  "SKU-9",
		}},
		SystemErrors: []DiagError{{
			Entity:   GroupEntityPair{EntityGroupId: FE_NONE},
			Code:     82,
			Category: DCGM_FR_EC_SOFTWARE_LIBRARY,
			Severity: DCGM_ERROR_MONITOR,
			Message:  "fixture diagnostic system error",
		}},
		Tests: []DiagTest{{
			Name:           "fixture_pcie",
			PluginName:     "fixture-plugin",
			Category:       "Hardware",
			Status:         "warn",
			Errors:         []DiagError{perGPUError},
			Info:           []DiagInfo{info},
			Results:        []DiagEntityResult{result},
			AuxDataVersion: 1,
			AuxData:        "fixture auxiliary data",
		}},
	}
}

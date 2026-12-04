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
#include "testdata/policy_native_fixture.h"
*/
import "C"

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	nativePolicyGroup         = 37
	nativePolicyFixtureHandle = 0x12345678
)

func TestSetPolicyForGroupNativeMarshalsMixedConditions(t *testing.T) {
	withNativePolicyFixture(t, func() {
		zeroThreshold := uint32(0)
		action := PolicyActionGPUReset
		validation := PolicyValidationShort
		otherAction := PolicyActionNone
		otherValidation := PolicyValidationNone
		err := SetPolicyForGroup(GroupHandle{handle: nativePolicyGroup},
			PolicyConfig{
				Condition:      ThermalPolicy,
				MaxTemperature: &zeroThreshold,
				Action:         &action,
				Validation:     &validation,
			},
			PolicyConfig{
				Condition:  XidPolicy,
				Action:     &otherAction,
				Validation: &otherValidation,
			},
		)
		require.NoError(t, err)

		requireNativePolicySetHeader(t, C.DCGM_POLICY_COND_THERMAL|C.DCGM_POLICY_COND_XID, C.DCGM_POLICY_ACTION_GPURESET, C.DCGM_POLICY_VALID_SV_SHORT)
		require.Equal(t, uint32(C.LLONG), uint32(C.policyNativeFixtureLastSetParameterTag(C.DCGM_POLICY_COND_IDX_THERMAL)))
		require.Zero(t, C.policyNativeFixtureLastSetParameterLong(C.DCGM_POLICY_COND_IDX_THERMAL))
		require.Equal(t, uint32(C.BOOL), uint32(C.policyNativeFixtureLastSetParameterTag(C.DCGM_POLICY_COND_IDX_XID)))
		require.Equal(t, uint32(1), uint32(C.policyNativeFixtureLastSetParameterBool(C.DCGM_POLICY_COND_IDX_XID)))
	})
}

func TestClearPolicyForGroupNativeSendsEmptyConditionMask(t *testing.T) {
	withNativePolicyFixture(t, func() {
		require.NoError(t, ClearPolicyForGroup(GroupHandle{handle: nativePolicyGroup}))

		requireNativePolicySetHeader(t, 0, C.DCGM_POLICY_ACTION_NONE, C.DCGM_POLICY_VALID_NONE)
		require.Zero(t, C.policyNativeFixtureLastSetParameterTag(C.DCGM_POLICY_COND_IDX_THERMAL))
	})
}

func TestSetPolicyForGroupNativeFailureAndInvalidCondition(t *testing.T) {
	withNativePolicyFixture(t, func() {
		err := SetPolicyForGroup(GroupHandle{handle: nativePolicyGroup}, PolicyConfig{Condition: PolicyCondition("unknown")})
		require.ErrorContains(t, err, "unknown policy condition")
		require.Zero(t, C.policyNativeFixtureSetCalls())

		threshold := uint32(0)
		err = SetPolicyForGroup(GroupHandle{handle: 51}, PolicyConfig{Condition: ThermalPolicy, MaxTemperature: &threshold})
		require.ErrorContains(t, err, "error setting policies")
		var native *Error
		require.ErrorAs(t, err, &native)
		require.Equal(t, int(DCGM_ST_NOT_CONFIGURED), int(native.Code))
		requireNativePolicySetHeader(t, C.DCGM_POLICY_COND_THERMAL, C.DCGM_POLICY_ACTION_NONE, C.DCGM_POLICY_VALID_NONE)
		require.Zero(t, C.policyNativeFixtureLastSetParameterLong(C.DCGM_POLICY_COND_IDX_THERMAL))
	})
}

func TestGetPolicyForGroupNativeReadback(t *testing.T) {
	withNativePolicyFixture(t, func() {
		status, err := GetPolicyForGroup(GroupHandle{handle: nativePolicyGroup})
		require.NoError(t, err)
		require.Equal(t, PolicyActionGPUReset, status.Action)
		require.Equal(t, PolicyValidationShort, status.Validation)
		require.Equal(t, map[PolicyCondition]interface{}{
			ThermalPolicy: uint32(86),
			XidPolicy:     true,
		}, status.Conditions)
		require.Equal(t, 1, int(C.policyNativeFixtureGetCalls()))
		require.Equal(t, 2, int(C.policyNativeFixtureLastGetCount()))
	})
}

type nativePolicySetupCase struct {
	name        string
	readMode    C.int
	wantSet     bool
	wantError   bool
	wantThermal uint32
	wantAction  PolicyAction
	wantValid   PolicyValidation
}

func TestListenForPolicyViolationsNativeSetupPaths(t *testing.T) {
	tests := []nativePolicySetupCase{
		{name: "missing policy uses defaults", readMode: C.POLICY_FIXTURE_READ_MISSING, wantSet: true, wantThermal: 100},
		{
			name:        "partial policy preserves threshold",
			readMode:    C.POLICY_FIXTURE_READ_THERMAL_ONLY,
			wantSet:     true,
			wantThermal: 86,
			wantAction:  PolicyActionGPUReset,
			wantValid:   PolicyValidationShort,
		},
		{name: "complete policy skips write", readMode: C.POLICY_FIXTURE_READ_ALL},
		{name: "unexpected read error stops setup", readMode: C.POLICY_FIXTURE_READ_FAILURE, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			checkNativePolicySetup(t, test)
		})
	}
}

func checkNativePolicySetup(t *testing.T, test nativePolicySetupCase) {
	t.Helper()
	withNativePolicyFixture(t, func() {
		C.policyNativeFixtureSetReadMode(test.readMode)
		ctx, cancel := context.WithCancel(context.Background())
		violations, err := ListenForPolicyViolationsForGroup(ctx, GroupHandle{handle: nativePolicyGroup}, ThermalPolicy, XidPolicy)
		if violations != nil {
			t.Cleanup(func() {
				cancel()
				requirePolicyChannelClosed(t, violations)
				waitForPolicyUnregister(t, policyCallbacks, int(C.policyNativeFixtureRegisterCalls()))
			})
		}
		wantCallOrder := []int{int(C.POLICY_FIXTURE_CALL_GET)}
		if test.wantSet {
			wantCallOrder = append(wantCallOrder, int(C.POLICY_FIXTURE_CALL_SET))
		}
		if !test.wantError {
			wantCallOrder = append(wantCallOrder, int(C.POLICY_FIXTURE_CALL_REGISTER))
		}
		if test.wantError {
			require.Nil(t, violations)
			var native *Error
			require.ErrorAs(t, err, &native)
			require.Equal(t, int(DCGM_ST_BADPARAM), int(native.Code))
			require.ErrorContains(t, err, "error getting policy before registering listener")
			require.Equal(t, 1, int(C.policyNativeFixtureGetCalls()))
			require.Zero(t, C.policyNativeFixtureSetCalls())
			require.Zero(t, C.policyNativeFixtureRegisterCalls())
			requirePolicyNativeCallOrder(t, wantCallOrder...)
			cancel()
			return
		}

		require.NoError(t, err)
		require.NotNil(t, violations)
		require.Equal(t, 1, int(C.policyNativeFixtureGetCalls()))
		require.Equal(t, 2, int(C.policyNativeFixtureLastGetCount()))
		require.Equal(t, 1, int(C.policyNativeFixtureRegisterCalls()))
		require.Equal(t, uint32(C.DCGM_POLICY_COND_THERMAL|C.DCGM_POLICY_COND_XID), uint32(C.policyNativeFixtureLastRegistrationCondition()))
		require.NotZero(t, C.policyNativeFixtureLastRegistrationData())
		requirePolicyNativeCallOrder(t, wantCallOrder...)
		if test.wantSet {
			require.Equal(t, 1, int(C.policyNativeFixtureSetCalls()))
			requireNativePolicySetHeader(t, C.DCGM_POLICY_COND_THERMAL|C.DCGM_POLICY_COND_XID,
				C.dcgmPolicyAction_t(test.wantAction), C.dcgmPolicyValidation_t(test.wantValid))
			require.Equal(t, uint64(test.wantThermal), uint64(C.policyNativeFixtureLastSetParameterLong(C.DCGM_POLICY_COND_IDX_THERMAL)))
			require.Equal(t, uint32(1), uint32(C.policyNativeFixtureLastSetParameterBool(C.DCGM_POLICY_COND_IDX_XID)))
		} else {
			require.Zero(t, C.policyNativeFixtureSetCalls())
		}

		cancelPolicyListener(t, cancel, violations)
		waitForPolicyUnregister(t, policyCallbacks, 1)
		require.Equal(t, uint64(nativePolicyGroup), uint64(C.policyNativeFixtureLastUnregistrationGroup()))
		require.Equal(t, uint32(C.DCGM_POLICY_COND_THERMAL|C.DCGM_POLICY_COND_XID), uint32(C.policyNativeFixtureLastUnregistrationCondition()))
	})
}

func TestWatchPolicyViolationsNativeCallbackRoutingAndCancellation(t *testing.T) {
	withNativePolicyFixture(t, func() {
		group := GroupHandle{handle: nativePolicyGroup}
		firstCtx, cancelFirst := context.WithCancel(context.Background())
		var first, second <-chan PolicyViolation
		var cancelSecond context.CancelFunc
		t.Cleanup(func() {
			cancelFirst()
			if cancelSecond != nil {
				cancelSecond()
			}
			if first != nil {
				requirePolicyChannelClosed(t, first)
			}
			if second != nil {
				requirePolicyChannelClosed(t, second)
			}
			if int(C.policyNativeFixtureRegisterCalls()) > int(C.policyNativeFixtureUnregisterCalls()) {
				waitForPolicyUnregister(t, policyCallbacks, int(C.policyNativeFixtureRegisterCalls()))
			}
		})
		var err error
		first, err = WatchPolicyViolationsForGroup(firstCtx, group, XidPolicy)
		require.NoError(t, err)
		secondCtx, cancel := context.WithCancel(context.Background())
		cancelSecond = cancel
		second, err = WatchPolicyViolationsForGroup(secondCtx, group, XidPolicy)
		require.NoError(t, err)

		require.Zero(t, C.policyNativeFixtureGetCalls())
		require.Zero(t, C.policyNativeFixtureSetCalls())
		require.Equal(t, 1, int(C.policyNativeFixtureRegisterCalls()))
		require.Equal(t, uint32(C.DCGM_POLICY_COND_XID), uint32(C.policyNativeFixtureLastRegistrationCondition()))
		registrationID := uint64(C.policyNativeFixtureLastRegistrationData())
		require.NotZero(t, registrationID)

		want := PolicyViolation{
			GPU:       9,
			Condition: XidPolicy,
			Timestamp: time.Unix(1_700_000_000, 0),
			Data:      XidPolicyCondition{ErrNum: 79},
		}
		require.Zero(t, C.policyNativeFixtureDeliverXid())
		requirePolicyViolation(t, first, want)
		requirePolicyViolation(t, second, want)

		cancelFirst()
		requirePolicyChannelClosed(t, first)
		require.Zero(t, C.policyNativeFixtureUnregisterCalls())
		require.Zero(t, C.policyNativeFixtureDeliverXid())
		requirePolicyViolation(t, second, want)

		cancelSecond()
		requirePolicyChannelClosed(t, second)
		waitForPolicyUnregister(t, policyCallbacks, 1)
		require.Equal(t, uint64(nativePolicyGroup), uint64(C.policyNativeFixtureLastUnregistrationGroup()))
		require.Equal(t, uint32(C.DCGM_POLICY_COND_XID), uint32(C.policyNativeFixtureLastUnregistrationCondition()))
	})
}

func TestPolicyNativeCallbackIgnoresStaleRegistrationWhileNewListenerIsLive(t *testing.T) {
	withNativePolicyFixture(t, func() {
		group := GroupHandle{handle: nativePolicyGroup}
		var first, second <-chan PolicyViolation
		var cancelFirst, cancelSecond context.CancelFunc
		t.Cleanup(func() {
			if cancelFirst != nil {
				cancelFirst()
			}
			if cancelSecond != nil {
				cancelSecond()
			}
			if first != nil {
				requirePolicyChannelClosed(t, first)
			}
			if second != nil {
				requirePolicyChannelClosed(t, second)
			}
			if int(C.policyNativeFixtureRegisterCalls()) > int(C.policyNativeFixtureUnregisterCalls()) {
				waitForPolicyUnregister(t, policyCallbacks, int(C.policyNativeFixtureRegisterCalls()))
			}
		})

		firstCtx, cancel := context.WithCancel(context.Background())
		cancelFirst = cancel
		var err error
		first, err = WatchPolicyViolationsForGroup(firstCtx, group, XidPolicy)
		require.NoError(t, err)
		staleRegistrationID := uint64(C.policyNativeFixtureLastRegistrationData())
		require.NotZero(t, staleRegistrationID)

		cancelFirst()
		requirePolicyChannelClosed(t, first)
		waitForPolicyUnregister(t, policyCallbacks, 1)

		secondCtx, cancel := context.WithCancel(context.Background())
		cancelSecond = cancel
		second, err = WatchPolicyViolationsForGroup(secondCtx, group, XidPolicy)
		require.NoError(t, err)
		liveRegistrationID := uint64(C.policyNativeFixtureLastRegistrationData())
		require.NotZero(t, liveRegistrationID)
		require.NotEqual(t, staleRegistrationID, liveRegistrationID)
		require.Equal(t, 2, int(C.policyNativeFixtureRegisterCalls()))

		require.Zero(t, C.policyNativeFixtureDeliverXidForUserData(C.uint64_t(staleRegistrationID)))
		requireNoPolicyViolation(t, second)
		requirePolicyChannelClosed(t, first)

		want := PolicyViolation{
			GPU:       9,
			Condition: XidPolicy,
			Timestamp: time.Unix(1_700_000_000, 0),
			Data:      XidPolicyCondition{ErrNum: 79},
		}
		require.Zero(t, C.policyNativeFixtureDeliverXid())
		requirePolicyViolation(t, second, want)

		cancelSecond()
		requirePolicyChannelClosed(t, second)
		waitForPolicyUnregister(t, policyCallbacks, 2)
	})
}

func withNativePolicyFixture(t *testing.T, run func()) {
	t.Helper()
	setupLinkedNativeFixture(t, dcgmHandle{handle: nativePolicyFixtureHandle}, 0)
	previousPolicyCallbacks := policyCallbacks
	previousFieldPolicyCallbacks := fieldPolicyCallbacks
	policyCallbacks = newPolicyDispatcher()
	fieldPolicyCallbacks = newFieldPolicySubscriptionRegistry()
	C.policyNativeFixtureReset()
	t.Cleanup(func() {
		C.policyNativeFixtureReset()
		policyCallbacks = previousPolicyCallbacks
		fieldPolicyCallbacks = previousFieldPolicyCallbacks
	})
	run()
}

func requireNativePolicySetHeader(t *testing.T, condition C.uint32_t, action C.dcgmPolicyAction_t, validation C.dcgmPolicyValidation_t) {
	t.Helper()
	require.Equal(t, 1, int(C.policyNativeFixtureSetCalls()))
	require.Equal(t, uint32(C.policyNativeFixtureExpectedVersion()), uint32(C.policyNativeFixtureLastSetVersion()))
	require.Equal(t, uint32(C.DCGM_OPERATION_MODE_AUTO), uint32(C.policyNativeFixtureLastSetMode()))
	require.Equal(t, uint32(C.DCGM_POLICY_ISOLATION_NONE), uint32(C.policyNativeFixtureLastSetIsolation()))
	require.Equal(t, uint32(action), uint32(C.policyNativeFixtureLastSetAction()))
	require.Equal(t, uint32(validation), uint32(C.policyNativeFixtureLastSetValidation()))
	require.Equal(t, uint32(condition), uint32(C.policyNativeFixtureLastSetCondition()))
}

func requirePolicyNativeCallOrder(t *testing.T, want ...int) {
	t.Helper()
	require.Equal(t, len(want), int(C.policyNativeFixtureCallOrderCount()))
	for index, call := range want {
		require.Equal(t, call, int(C.policyNativeFixtureCallOrderAt(C.uint(index))))
	}
}

func requirePolicyViolation(t *testing.T, channel <-chan PolicyViolation, expected PolicyViolation) {
	t.Helper()
	select {
	case got, open := <-channel:
		require.True(t, open)
		require.Equal(t, expected, got)
	default:
		t.Fatal("native policy callback returned without delivering a violation")
	}
}

func requireNoPolicyViolation(t *testing.T, channel <-chan PolicyViolation) {
	t.Helper()
	select {
	case got, open := <-channel:
		if open {
			t.Fatalf("stale native callback reached a live listener: %+v", got)
		}
	default:
	}
}

func cancelPolicyListener(t *testing.T, cancel context.CancelFunc, channel <-chan PolicyViolation) {
	t.Helper()
	cancel()
	requirePolicyChannelClosed(t, channel)
}

func requirePolicyChannelClosed(t *testing.T, channel <-chan PolicyViolation) {
	t.Helper()
	select {
	case _, open := <-channel:
		require.False(t, open)
	case <-time.After(time.Second):
		t.Fatal("policy listener channel did not close after cancellation")
	}
}

func waitForPolicyUnregister(t *testing.T, dispatcher *policyDispatcher, expectedCalls int) {
	t.Helper()
	require.Eventually(t, func() bool {
		dispatcher.mu.Lock()
		defer dispatcher.mu.Unlock()
		return len(dispatcher.registrations) == 0 && int(C.policyNativeFixtureUnregisterCalls()) == expectedCalls
	}, time.Second, time.Millisecond)
}

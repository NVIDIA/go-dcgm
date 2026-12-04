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
#include "testdata/field_policy_native_fixture.h"
*/
import "C"

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	nativeFieldPolicyID        uint64 = 0x123456789abcdef0
	nativeFieldPolicyCreatedID uint64 = 0x0fedcba987654321
	nativeFieldPolicySecondID  uint64 = 0x200000002
)

func TestCreateAndModifyFieldPolicyNativeRequests(t *testing.T) {
	withNativeFieldPolicyFixture(t, func() {
		spec := FieldPolicySpec{
			FieldID:          DCGM_FI_DEV_GPU_TEMP,
			Name:             "create-temperature",
			Threshold:        78.5,
			Operator:         FieldPolicyGreaterThanOrEqual,
			Entities:         []GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: 7}, {EntityGroupId: FE_SWITCH, EntityId: 2}},
			Channels:         FieldPolicyChannelConsole | FieldPolicyChannelCallback,
			Enabled:          true,
			RateLimitSeconds: 19,
		}
		policyID, err := CreateFieldPolicy(spec)
		require.NoError(t, err)
		require.Equal(t, nativeFieldPolicyCreatedID, policyID)
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().createCalls))

		request := nativeFieldPolicyFixtureState().lastCreateRequest
		require.Equal(t, uint16(spec.FieldID), uint16(request.fieldId))
		require.Equal(t, spec.Name, C.GoString(&request.name[0]))
		require.Equal(t, spec.Threshold, float64(request.threshold))
		require.Equal(t, uint32(spec.Operator), uint32(request.policyOperator))
		require.Equal(t, uint32(len(spec.Entities)), uint32(request.entityCount))
		for i, entity := range spec.Entities {
			require.Equal(t, uint32(entity.EntityGroupId), uint32(request.entities[i].entityGroupId))
			require.Equal(t, entity.EntityId, uint(request.entities[i].entityId))
		}
		require.Equal(t, uint32(spec.Channels), uint32(request.channelMask))
		require.Equal(t, uint32(1), uint32(request.enabled))
		require.Equal(t, uint32(spec.RateLimitSeconds), uint32(request.rateLimitSec))

		want := FieldPolicy{
			PolicyID:               nativeFieldPolicyCreatedID,
			FieldID:                DCGM_FI_DEV_GPU_TEMP,
			Name:                   "modified-temperature",
			CurrentValue:           83.25,
			Threshold:              82.5,
			Operator:               FieldPolicyLessThanOrEqual,
			Entities:               []GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: 8}, {EntityGroupId: FE_SWITCH, EntityId: 4}},
			Channels:               FieldPolicyChannelFile | FieldPolicyChannelCallback,
			Enabled:                false,
			RateLimitSeconds:       33,
			CreatedAt:              time.UnixMicro(1_700_000_003_123_456),
			ViolationCount:         12,
			LastTriggeredTimestamp: time.UnixMicro(1_700_000_004_123_456),
		}
		require.NoError(t, ModifyFieldPolicy(want))
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().modifyCalls))

		modified := nativeFieldPolicyFixtureState().lastModifiedPolicy
		require.Equal(t, uint32(C.fieldPolicyNativeFixtureExpectedInfoVersion()), uint32(modified.version))
		require.Equal(t, want.PolicyID, uint64(modified.policyId))
		require.Equal(t, uint16(want.FieldID), uint16(modified.fieldId))
		require.Equal(t, want.Name, C.GoString(&modified.name[0]))
		require.Equal(t, want.CurrentValue, float64(modified.currentValue))
		require.Equal(t, want.Threshold, float64(modified.threshold))
		require.Equal(t, uint32(want.Operator), uint32(modified.policyOperator))
		require.Equal(t, uint32(len(want.Entities)), uint32(modified.entityCount))
		for i, entity := range want.Entities {
			require.Equal(t, uint32(entity.EntityGroupId), uint32(modified.entities[i].entityGroupId))
			require.Equal(t, entity.EntityId, uint(modified.entities[i].entityId))
		}
		require.Equal(t, uint32(want.Channels), uint32(modified.channelMask))
		require.Equal(t, uint32(C.DCGM_POLICY_STATE_DISABLED), uint32(modified.state))
		require.Equal(t, uint32(want.RateLimitSeconds), uint32(modified.rateLimitSec))
		require.Equal(t, want.CreatedAt.UnixMicro(), int64(modified.createdAt))
		require.Equal(t, uint32(want.ViolationCount), uint32(modified.violationCount))
		require.Equal(t, want.LastTriggeredTimestamp.UnixMicro(), int64(modified.lastTriggeredTimestamp))
	})
}

func TestCreateFieldPolicyWithoutTargetsPassesNilPointerAndZeroCount(t *testing.T) {
	withNativeFieldPolicyFixture(t, func() {
		_, err := CreateFieldPolicy(FieldPolicySpec{
			FieldID:  DCGM_FI_DEV_GPU_TEMP,
			Name:     "all-targets",
			Operator: FieldPolicyGreaterThan,
		})
		require.NoError(t, err)

		request := nativeFieldPolicyFixtureState().lastCreateRequest
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().createCalls))
		require.Equal(t, uint32(0), uint32(request.entityCount))
		require.Equal(t, 1, int(request.entitiesNull))
	})
}

func TestGetFieldPolicyNativeReadback(t *testing.T) {
	withNativeFieldPolicyFixture(t, func() {
		got, err := GetFieldPolicy(DCGM_FI_DEV_GPU_TEMP, nativeFieldPolicyID)
		require.NoError(t, err)
		require.Equal(t, nativeFieldPolicy(), got)
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().getOneCalls))
		require.Equal(t, uint16(DCGM_FI_DEV_GPU_TEMP), uint16(nativeFieldPolicyFixtureState().lastGetOneFieldID))
		require.Equal(t, nativeFieldPolicyID, uint64(nativeFieldPolicyFixtureState().lastGetOnePolicyID))
	})
}

func TestGetAllFieldPoliciesNativeReadbackAndGrowth(t *testing.T) {
	t.Run("readback", func(t *testing.T) {
		withNativeFieldPolicyFixture(t, func() {
			policies, err := GetAllFieldPolicies()
			require.NoError(t, err)
			require.Equal(t, []FieldPolicy{nativeFieldPolicy(), nativeSecondFieldPolicy()}, policies)
			require.Equal(t, 2, int(nativeFieldPolicyFixtureState().getAllCalls))
			require.Equal(t, uint32(2), uint32(nativeFieldPolicyFixtureState().lastGetAllCapacity))
		})
	})

	t.Run("list grows during readback", func(t *testing.T) {
		withNativeFieldPolicyFixture(t, func() {
			C.fieldPolicyNativeFixtureSetListMode(C.FIELD_POLICY_FIXTURE_LIST_GROWS)
			policies, err := GetAllFieldPolicies()
			require.Nil(t, policies)
			require.ErrorContains(t, err, "field-policy list grew from 1 to 2 entries")
			require.Equal(t, 2, int(nativeFieldPolicyFixtureState().getAllCalls))
			require.Equal(t, uint32(1), uint32(nativeFieldPolicyFixtureState().lastGetAllCapacity))
		})
	})
}

func TestFieldPolicyEnableDisableAndDeleteNativeTargets(t *testing.T) {
	withNativeFieldPolicyFixture(t, func() {
		fieldID := DCGM_FI_DEV_GPU_TEMP
		require.NoError(t, EnableFieldPolicy(fieldID, nativeFieldPolicyID))
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().enableCalls))
		require.Equal(t, uint16(fieldID), uint16(nativeFieldPolicyFixtureState().lastEnableFieldID))
		require.Equal(t, nativeFieldPolicyID, uint64(nativeFieldPolicyFixtureState().lastEnablePolicyID))

		require.NoError(t, DisableFieldPolicy(fieldID, nativeFieldPolicyID))
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().disableCalls))
		require.Equal(t, uint16(fieldID), uint16(nativeFieldPolicyFixtureState().lastDisableFieldID))
		require.Equal(t, nativeFieldPolicyID, uint64(nativeFieldPolicyFixtureState().lastDisablePolicyID))

		require.NoError(t, DeleteFieldPolicy(fieldID, nativeFieldPolicyID))
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().deleteCalls))
		require.Equal(t, uint16(fieldID), uint16(nativeFieldPolicyFixtureState().lastDeleteFieldID))
		require.Equal(t, nativeFieldPolicyID, uint64(nativeFieldPolicyFixtureState().lastDeletePolicyID))
		require.Zero(t, nativeFieldPolicyFixtureState().lastDeleteAll)

		require.NoError(t, DeleteAllFieldPolicies())
		require.Equal(t, 2, int(nativeFieldPolicyFixtureState().deleteCalls))
		require.Zero(t, nativeFieldPolicyFixtureState().lastDeleteFieldID)
		require.Zero(t, nativeFieldPolicyFixtureState().lastDeletePolicyID)
		require.Equal(t, uint32(1), uint32(nativeFieldPolicyFixtureState().lastDeleteAll))
	})
}

func TestFieldPolicyNativeOperationsSeparateRejectionsFromMissingSymbols(t *testing.T) {
	operations := []struct {
		name         string
		symbol       string
		call         func() error
		calls        func() int
		assertTarget func(*testing.T)
	}{
		{
			name:   "enable",
			symbol: "dcgmPolicyEnable",
			call:   func() error { return EnableFieldPolicy(DCGM_FI_DEV_GPU_TEMP, nativeFieldPolicyID) },
			calls:  func() int { return int(nativeFieldPolicyFixtureState().enableCalls) },
			assertTarget: func(t *testing.T) {
				require.Equal(t, uint16(DCGM_FI_DEV_GPU_TEMP), uint16(nativeFieldPolicyFixtureState().lastEnableFieldID))
				require.Equal(t, nativeFieldPolicyID, uint64(nativeFieldPolicyFixtureState().lastEnablePolicyID))
			},
		},
		{
			name:   "disable",
			symbol: "dcgmPolicyDisable",
			call:   func() error { return DisableFieldPolicy(DCGM_FI_DEV_GPU_TEMP, nativeFieldPolicyID) },
			calls:  func() int { return int(nativeFieldPolicyFixtureState().disableCalls) },
			assertTarget: func(t *testing.T) {
				require.Equal(t, uint16(DCGM_FI_DEV_GPU_TEMP), uint16(nativeFieldPolicyFixtureState().lastDisableFieldID))
				require.Equal(t, nativeFieldPolicyID, uint64(nativeFieldPolicyFixtureState().lastDisablePolicyID))
			},
		},
		{
			name:   "delete one",
			symbol: "dcgmPolicyDelete",
			call:   func() error { return DeleteFieldPolicy(DCGM_FI_DEV_GPU_TEMP, nativeFieldPolicyID) },
			calls:  func() int { return int(nativeFieldPolicyFixtureState().deleteCalls) },
			assertTarget: func(t *testing.T) {
				require.Equal(t, uint16(DCGM_FI_DEV_GPU_TEMP), uint16(nativeFieldPolicyFixtureState().lastDeleteFieldID))
				require.Equal(t, nativeFieldPolicyID, uint64(nativeFieldPolicyFixtureState().lastDeletePolicyID))
				require.Zero(t, nativeFieldPolicyFixtureState().lastDeleteAll)
			},
		},
		{
			name:   "delete all",
			symbol: "dcgmPolicyDelete",
			call:   DeleteAllFieldPolicies,
			calls:  func() int { return int(nativeFieldPolicyFixtureState().deleteCalls) },
			assertTarget: func(t *testing.T) {
				require.Zero(t, nativeFieldPolicyFixtureState().lastDeleteFieldID)
				require.Zero(t, nativeFieldPolicyFixtureState().lastDeletePolicyID)
				require.Equal(t, uint32(1), uint32(nativeFieldPolicyFixtureState().lastDeleteAll))
			},
		},
	}

	for _, operation := range operations {
		t.Run(operation.name+" native rejection", func(t *testing.T) {
			withNativeFieldPolicyFixture(t, func() {
				C.fieldPolicyNativeFixtureSetOperationStatuses(C.DCGM_ST_NOT_CONFIGURED, C.DCGM_ST_NOT_CONFIGURED, C.DCGM_ST_NOT_CONFIGURED)
				err := operation.call()
				var native *Error
				require.ErrorAs(t, err, &native)
				require.Equal(t, int(DCGM_ST_NOT_CONFIGURED), int(native.Code))
				require.False(t, IsFeatureUnavailable(err))
				require.Equal(t, 1, operation.calls())
				operation.assertTarget(t)
			})
		})

		t.Run(operation.name+" missing symbol", func(t *testing.T) {
			withNativeFieldPolicyFixture(t, func() {
				library := C.fieldPolicyNativeFixtureOpenNoPolicyLibrary()
				require.NotNil(t, library, "expected to open the system math library")
				previousLibrary := dcgmLibHandle
				dcgmLibHandle = library
				t.Cleanup(func() {
					dcgmLibHandle = previousLibrary
					require.Zero(t, C.fieldPolicyNativeFixtureCloseLibrary(library))
				})

				require.False(t, dcgmSymbolAvailable(operation.symbol))
				err := operation.call()
				var unavailable *FeatureUnavailableError
				require.ErrorAs(t, err, &unavailable)
				require.True(t, IsFeatureUnavailable(err))
				require.Equal(t, fieldPolicyFeature, unavailable.Feature)
				require.Equal(t, operation.symbol, unavailable.Symbol)
				var native *Error
				require.NotErrorAs(t, err, &native)
				require.Zero(t, nativeFieldPolicyFixtureState().enableCalls)
				require.Zero(t, nativeFieldPolicyFixtureState().disableCalls)
				require.Zero(t, nativeFieldPolicyFixtureState().deleteCalls)
			})
		})
	}
}

func TestGetFieldPolicyViolationsNativeCursorAndPayload(t *testing.T) {
	withNativeFieldPolicyFixture(t, func() {
		since := time.UnixMicro(1_700_000_000_000_000)
		violations, err := GetFieldPolicyViolations(since)
		require.NoError(t, err)
		require.Equal(t, []FieldPolicyViolation{{
			PolicyID:     nativeFieldPolicyID,
			PolicyName:   "native-temperature",
			FieldName:    "GPU temperature",
			FieldID:      DCGM_FI_DEV_GPU_TEMP,
			Entity:       GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 3},
			CurrentValue: 90.25,
			Threshold:    88.5,
			Operator:     FieldPolicyGreaterThanOrEqual,
			Channels:     FieldPolicyChannelConsole | FieldPolicyChannelCallback,
			Timestamp:    time.UnixMicro(1_700_000_000_123_456),
		}}, violations)
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().violationCalls))
		require.Equal(t, since.UnixMicro(), int64(nativeFieldPolicyFixtureState().lastViolationSince))
		require.Equal(t, uint32(MaxFieldPolicyViolations), uint32(nativeFieldPolicyFixtureState().lastViolationCapacity))
	})
}

func TestSubscribeFieldPolicyViolationsNativeCallbackAndClose(t *testing.T) {
	withNativeFieldPolicyFixture(t, func() {
		var subscription *FieldPolicySubscription
		t.Cleanup(func() {
			if subscription == nil {
				return
			}
			require.NoError(t, subscription.Close())
			requireFieldPolicyChannelClosed(t, subscription.Violations)
		})

		fieldID := DCGM_FI_DEV_POWER_USAGE
		subscription, err := SubscribeFieldPolicyViolations(fieldID, nativeFieldPolicySecondID, 2)
		require.NoError(t, err)
		require.Equal(t, 2, cap(subscription.Violations))
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().registerCalls))
		require.Equal(t, uint16(fieldID), uint16(nativeFieldPolicyFixtureState().lastRegisterFieldID))
		require.Equal(t, nativeFieldPolicySecondID, uint64(nativeFieldPolicyFixtureState().lastRegisterPolicyID))
		registrationID := uint64(nativeFieldPolicyFixtureState().lastRegisterUserData)
		require.Equal(t, subscription.id, registrationID)

		require.Zero(t, C.fieldPolicyNativeFixtureDeliverCallback())
		select {
		case got, open := <-subscription.Violations:
			require.True(t, open)
			require.Equal(t, nativeFieldPolicyCallbackViolation(), got)
		default:
			t.Fatal("native field-policy callback returned without delivering a violation")
		}

		require.NoError(t, subscription.Close())
		requireFieldPolicyChannelClosed(t, subscription.Violations)
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().unregisterCalls))
		require.Equal(t, uint16(fieldID), uint16(nativeFieldPolicyFixtureState().lastUnregisterFieldID))
		require.Equal(t, nativeFieldPolicySecondID, uint64(nativeFieldPolicyFixtureState().lastUnregisterPolicyID))
		require.Equal(t, -1, int(C.fieldPolicyNativeFixtureDeliverCallback()))
		require.NoError(t, subscription.Close())
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().unregisterCalls))
	})
}

func TestFieldPolicyUnregisterRunsBeforeSubscriptionChannelCloses(t *testing.T) {
	withNativeFieldPolicyFixture(t, func() {
		subscription, err := SubscribeFieldPolicyViolations(DCGM_FI_DEV_POWER_USAGE, nativeFieldPolicySecondID, 1)
		require.NoError(t, err)
		C.fieldPolicyNativeFixtureSetDeliverDuringUnregister(1)

		require.NoError(t, subscription.Close())
		require.Equal(t, 0, int(nativeFieldPolicyFixtureState().unregisterCallbackResult))
		requireFieldPolicyViolation(t, subscription.Violations, nativeFieldPolicyCallbackViolation())
		requireFieldPolicyChannelClosed(t, subscription.Violations)
		require.Equal(t, 1, int(nativeFieldPolicyFixtureState().unregisterCalls))
	})
}

func TestFieldPolicyNativeCallbackIgnoresStaleRegistrationWhileNewSubscriptionIsLive(t *testing.T) {
	withNativeFieldPolicyFixture(t, func() {
		fieldID := DCGM_FI_DEV_POWER_USAGE
		var first, second *FieldPolicySubscription
		t.Cleanup(func() {
			if first != nil {
				require.NoError(t, first.Close())
				requireFieldPolicyChannelClosed(t, first.Violations)
			}
			if second != nil {
				require.NoError(t, second.Close())
				requireFieldPolicyChannelClosed(t, second.Violations)
			}
		})

		var err error
		first, err = SubscribeFieldPolicyViolations(fieldID, nativeFieldPolicySecondID, 2)
		require.NoError(t, err)
		staleRegistrationID := first.id
		require.NoError(t, first.Close())
		requireFieldPolicyChannelClosed(t, first.Violations)

		second, err = SubscribeFieldPolicyViolations(fieldID, nativeFieldPolicySecondID, 2)
		require.NoError(t, err)
		liveRegistrationID := second.id
		require.NotEqual(t, staleRegistrationID, liveRegistrationID)
		require.Equal(t, 2, int(nativeFieldPolicyFixtureState().registerCalls))
		require.Equal(t, liveRegistrationID, uint64(nativeFieldPolicyFixtureState().lastRegisterUserData))

		require.Zero(t, C.fieldPolicyNativeFixtureDeliverCallbackWithUserData(C.uint64_t(staleRegistrationID)))
		requireFieldPolicyChannelEmpty(t, second.Violations)
		requireFieldPolicyChannelClosed(t, first.Violations)

		require.Zero(t, C.fieldPolicyNativeFixtureDeliverCallback())
		requireFieldPolicyViolation(t, second.Violations, nativeFieldPolicyCallbackViolation())
		require.NoError(t, second.Close())
		requireFieldPolicyChannelClosed(t, second.Violations)
		require.Equal(t, 2, int(nativeFieldPolicyFixtureState().unregisterCalls))
	})
}

func nativeFieldPolicy() FieldPolicy {
	return FieldPolicy{
		PolicyID:               nativeFieldPolicyID,
		FieldID:                DCGM_FI_DEV_GPU_TEMP,
		Name:                   "native-temperature",
		CurrentValue:           81.5,
		Threshold:              80,
		Operator:               FieldPolicyGreaterThan,
		Entities:               []GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: 3}, {EntityGroupId: FE_SWITCH, EntityId: 2}},
		Channels:               FieldPolicyChannelConsole | FieldPolicyChannelCallback,
		Enabled:                true,
		RateLimitSeconds:       7,
		CreatedAt:              time.UnixMicro(1_700_000_000_123_456),
		ViolationCount:         9,
		LastTriggeredTimestamp: time.UnixMicro(1_700_000_001_123_456),
	}
}

func nativeSecondFieldPolicy() FieldPolicy {
	return FieldPolicy{
		PolicyID:         nativeFieldPolicySecondID,
		FieldID:          DCGM_FI_DEV_POWER_USAGE,
		Name:             "native-power",
		CurrentValue:     513.5,
		Threshold:        500,
		Operator:         FieldPolicyGreaterThanOrEqual,
		Entities:         []GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: 4}},
		Channels:         FieldPolicyChannelFile,
		Enabled:          false,
		RateLimitSeconds: 3,
	}
}

func nativeFieldPolicyCallbackViolation() FieldPolicyViolation {
	return FieldPolicyViolation{
		PolicyID:     nativeFieldPolicySecondID,
		PolicyName:   "callback-power",
		FieldName:    "GPU power usage",
		FieldID:      DCGM_FI_DEV_POWER_USAGE,
		Entity:       GroupEntityPair{EntityGroupId: FE_GPU, EntityId: 6},
		CurrentValue: 621.25,
		Threshold:    600.5,
		Operator:     FieldPolicyGreaterThan,
		Channels:     FieldPolicyChannelCallback,
		Timestamp:    time.UnixMicro(1_700_000_004_123_456),
	}
}

func nativeFieldPolicyFixtureState() *C.fieldPolicyNativeFixtureState_t {
	return C.fieldPolicyNativeFixtureGetState()
}

func withNativeFieldPolicyFixture(t *testing.T, run func()) {
	t.Helper()
	withNativePolicyFixture(t, func() {
		C.fieldPolicyNativeFixtureReset()
		t.Cleanup(func() { C.fieldPolicyNativeFixtureReset() })
		run()
	})
}

func requireFieldPolicyChannelClosed(t *testing.T, channel <-chan FieldPolicyViolation) {
	t.Helper()
	select {
	case _, open := <-channel:
		require.False(t, open)
	default:
		t.Fatal("field-policy subscription remained open after Close")
	}
}

func requireFieldPolicyChannelEmpty(t *testing.T, channel <-chan FieldPolicyViolation) {
	t.Helper()
	select {
	case got, open := <-channel:
		if open {
			t.Fatalf("stale native callback reached a live field-policy subscription: %+v", got)
		}
	default:
	}
}

func requireFieldPolicyViolation(t *testing.T, channel <-chan FieldPolicyViolation, expected FieldPolicyViolation) {
	t.Helper()
	select {
	case got, open := <-channel:
		require.True(t, open)
		require.Equal(t, expected, got)
	default:
		t.Fatal("native field-policy callback returned without delivering a violation")
	}
}

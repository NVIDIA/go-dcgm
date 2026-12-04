//go:build linux && cgo

package dcgm

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// TestSubscribePolicyWithCallsRollsBack checks listener rollback after setup or registration fails.
func TestSubscribePolicyWithCallsRollsBack(t *testing.T) {
	setupErr := errors.New("setup failed")
	registerErr := errors.New("register failed")
	condition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)
	for _, tt := range []struct {
		name       string
		setupError error
		regError   error
	}{
		{name: "setup failure", setupError: setupErr},
		{name: "register failure", regError: registerErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dispatcher := newPolicyDispatcher()
			m := NewMockPolicyRegistrationCalls(gomock.NewController(t))
			group := policyTestGroupHandle(55)
			if tt.regError != nil {
				m.EXPECT().registerPolicyNative(group, uint32(condition), gomock.Any()).Return(tt.regError)
			}
			_, err := subscribePolicyWithCalls(m, dispatcher, context.Background(), group, condition, 1, func() error {
				return tt.setupError
			})
			want := tt.setupError
			if want == nil {
				want = tt.regError
			}
			require.ErrorIs(t, err, want)
			require.Empty(t, dispatcher.subscriptions)
			require.Empty(t, dispatcher.registrations)
		})
	}
}

func TestSubscribePolicyWithCallsPreCanceledDoesNotRegister(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	m := NewMockPolicyRegistrationCalls(gomock.NewController(t))
	group := policyTestGroupHandle(56)
	condition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	setupCalled := false
	_, err := subscribePolicyWithCalls(m, dispatcher, ctx, group, condition, 1, func() error {
		setupCalled = true
		return nil
	})

	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, setupCalled)
	assert.Empty(t, dispatcher.subscriptions)
	assert.Empty(t, dispatcher.registrations)
	assert.Empty(t, dispatcher.registeredByGroup)
}

// TestSubscribePolicyWithCallsUnregistersOnCancel checks that cancellation
// unregisters the DCGM callback and closes the subscription channel.
func TestSubscribePolicyWithCallsUnregistersOnCancel(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	m := NewMockPolicyRegistrationCalls(gomock.NewController(t))
	group := policyTestGroupHandle(55)
	condition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)
	m.EXPECT().registerPolicyNative(group, uint32(condition), gomock.Any()).Return(nil)
	m.EXPECT().unregisterPolicyNative(group, uint32(condition)).Return(nil)

	ctx, cancel := context.WithCancel(context.Background())
	violations, err := subscribePolicyWithCalls(m, dispatcher, ctx, group, condition, 1, nil)
	require.NoError(t, err)
	cancel()

	require.Eventually(t, func() bool {
		dispatcher.mu.Lock()
		defer dispatcher.mu.Unlock()
		return len(dispatcher.registrations) == 0
	}, time.Second, time.Millisecond)
	_, open := <-violations
	require.False(t, open)
}

func TestRegisterUnknownConditionErrors(t *testing.T) {
	_, err := translateConditions(nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least one policy condition")

	_, err = translateConditions([]PolicyCondition{PolicyCondition("unknown policy")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown policy condition")
}

func TestConcurrentPolicySubscribers(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1001)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	_, first, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)

	_, second, duplicateRegistration := dispatcher.addSubscription(group, xidCondition, 1)
	require.Nil(t, duplicateRegistration)

	violation := PolicyViolation{
		Condition: XidPolicy,
		Data:      XidPolicyCondition{ErrNum: 79},
	}
	dispatcher.deliver(registration.id, violation)

	assert.Equal(t, violation, receivePolicyViolation(t, first))
	assert.Equal(t, violation, receivePolicyViolation(t, second))
}

func TestPolicyDispatcherSlowConsumerDrop(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1002)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	_, slow, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)
	_, fast, _ := dispatcher.addSubscription(group, xidCondition, 1)

	first := PolicyViolation{
		Condition: XidPolicy,
		Data:      XidPolicyCondition{ErrNum: 31},
	}
	second := PolicyViolation{
		Condition: XidPolicy,
		Data:      XidPolicyCondition{ErrNum: 79},
	}

	dispatcher.deliver(registration.id, first)
	assert.Equal(t, first, receivePolicyViolation(t, fast))

	done := make(chan struct{})
	go func() {
		dispatcher.deliver(registration.id, second)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("deliver blocked on a full subscriber channel")
	}

	assert.Equal(t, second, receivePolicyViolation(t, fast))
	assert.Equal(t, uint64(1), dispatcher.dropped())
	assert.Equal(t, first, receivePolicyViolation(t, slow))
	assertNoPolicyViolation(t, slow)
}

func TestPolicyListenerLifecycle(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1003)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	firstID, first, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)
	_, second, _ := dispatcher.addSubscription(group, xidCondition, 1)

	closed, unregisters := dispatcher.removeSubscription(firstID)
	require.Equal(t, first, closed)
	assert.Empty(t, unregisters)
	close(closed)

	_, channelOpen := <-first
	assert.False(t, channelOpen)

	violation := PolicyViolation{
		Condition: XidPolicy,
		Data:      XidPolicyCondition{ErrNum: 43},
	}
	dispatcher.deliver(registration.id, violation)

	assert.Equal(t, violation, receivePolicyViolation(t, second))
}

func TestPolicyDispatcherDifferentGroupsIsolated(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	_, groupA, registrationA := dispatcher.addSubscription(
		policyTestGroupHandle(2001),
		xidCondition,
		1,
	)
	require.NotNil(t, registrationA)
	_, groupB, registrationB := dispatcher.addSubscription(
		policyTestGroupHandle(2002),
		xidCondition,
		1,
	)
	require.NotNil(t, registrationB)

	violation := PolicyViolation{
		Condition: XidPolicy,
		Data:      XidPolicyCondition{ErrNum: 95},
	}
	dispatcher.deliver(registrationA.id, violation)

	assert.Equal(t, violation, receivePolicyViolation(t, groupA))
	assertNoPolicyViolation(t, groupB)
}

func TestPolicyDispatcherFinalSubscriberReset(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1004)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	firstID, first, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)

	closed, unregisters := dispatcher.removeSubscription(firstID)
	require.Equal(t, first, closed)
	require.Len(t, unregisters, 1)
	assert.Equal(t, xidCondition, unregisters[0].condition)
	close(closed)

	dispatcher.mu.Lock()
	assert.Contains(t, dispatcher.registrations, registration.id)
	assert.Equal(t, xidCondition, dispatcher.registeredByGroup[group.GetHandle()])
	dispatcher.mu.Unlock()

	dispatcher.clearRegistrations(unregisters)

	_, second, nextRegistration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, nextRegistration)
	require.NotEqual(t, registration.id, nextRegistration.id)
	close(second)
}

func TestPolicyDispatcherSameGroupUnregistersOnlyUnusedCondition(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1010)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)
	thermalCondition, ok := policyConditionMask(ThermalPolicy)
	require.True(t, ok)

	xidSubID, xidCh, xidRegistration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, xidRegistration)
	_, thermalCh, thermalRegistration := dispatcher.addSubscription(group, thermalCondition, 1)
	require.NotNil(t, thermalRegistration)

	closed, unregisters := dispatcher.removeSubscription(xidSubID)
	require.Equal(t, xidCh, closed)
	require.Len(t, unregisters, 1)
	assert.Equal(t, xidCondition, unregisters[0].condition)
	close(closed)

	dispatcher.clearRegistrations(unregisters)

	dispatcher.mu.Lock()
	assert.Equal(t, thermalCondition, dispatcher.registeredByGroup[group.GetHandle()])
	assert.NotContains(t, dispatcher.registrations, xidRegistration.id)
	assert.Contains(t, dispatcher.registrations, thermalRegistration.id)
	dispatcher.mu.Unlock()

	violation := PolicyViolation{Condition: ThermalPolicy}
	dispatcher.deliver(thermalRegistration.id, violation)
	assert.Equal(t, violation, receivePolicyViolation(t, thermalCh))
}

func TestPolicyDispatcherDifferentGroupsUnregistersUnusedGroupOnly(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	groupA := policyTestGroupHandle(1011)
	groupB := policyTestGroupHandle(1012)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	groupASubID, groupACh, groupARegistration := dispatcher.addSubscription(groupA, xidCondition, 1)
	require.NotNil(t, groupARegistration)
	_, groupBCh, groupBRegistration := dispatcher.addSubscription(groupB, xidCondition, 1)
	require.NotNil(t, groupBRegistration)

	closed, unregisters := dispatcher.removeSubscription(groupASubID)
	require.Equal(t, groupACh, closed)
	require.Len(t, unregisters, 1)
	assert.Equal(t, groupA.GetHandle(), unregisters[0].group.GetHandle())
	assert.Equal(t, xidCondition, unregisters[0].condition)
	close(closed)

	dispatcher.clearRegistrations(unregisters)

	dispatcher.mu.Lock()
	assert.NotContains(t, dispatcher.registeredByGroup, groupA.GetHandle())
	assert.NotContains(t, dispatcher.registrations, groupARegistration.id)
	assert.Equal(t, xidCondition, dispatcher.registeredByGroup[groupB.GetHandle()])
	assert.Contains(t, dispatcher.registrations, groupBRegistration.id)
	dispatcher.mu.Unlock()

	violation := PolicyViolation{Condition: XidPolicy}
	dispatcher.deliver(groupBRegistration.id, violation)
	assert.Equal(t, violation, receivePolicyViolation(t, groupBCh))
}

func TestPolicyDispatcherCombinedRegistrationUnregistersOnlyUnusedCondition(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1013)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)
	thermalCondition, ok := policyConditionMask(ThermalPolicy)
	require.True(t, ok)

	combinedCondition := xidCondition | thermalCondition
	combinedSubID, combinedCh, combinedRegistration := dispatcher.addSubscription(group, combinedCondition, 2)
	require.NotNil(t, combinedRegistration)
	_, thermalCh, thermalRegistration := dispatcher.addSubscription(group, thermalCondition, 1)
	require.Nil(t, thermalRegistration)

	closed, unregisters := dispatcher.removeSubscription(combinedSubID)
	require.Equal(t, combinedCh, closed)
	require.Len(t, unregisters, 1)
	assert.Equal(t, xidCondition, unregisters[0].condition)
	close(closed)

	dispatcher.clearRegistrations(unregisters)

	dispatcher.mu.Lock()
	require.Contains(t, dispatcher.registrations, combinedRegistration.id)
	assert.Equal(t, thermalCondition, dispatcher.registrations[combinedRegistration.id].conditions)
	assert.Equal(t, thermalCondition, dispatcher.registeredByGroup[group.GetHandle()])
	dispatcher.mu.Unlock()

	violation := PolicyViolation{Condition: ThermalPolicy}
	dispatcher.deliver(combinedRegistration.id, violation)
	assert.Equal(t, violation, receivePolicyViolation(t, thermalCh))
}

func TestPolicyDispatcherClearRegistrationKeepsStateOnUnregisterFailure(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1005)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	firstID, first, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)

	closed, unregisters := dispatcher.removeSubscription(firstID)
	require.Equal(t, first, closed)
	require.Len(t, unregisters, 1)
	close(closed)

	_, next, nextRegistration := dispatcher.addSubscription(group, xidCondition, 1)
	require.Nil(t, nextRegistration)

	violation := PolicyViolation{
		Condition: XidPolicy,
		Data:      XidPolicyCondition{ErrNum: 48},
	}
	dispatcher.deliver(registration.id, violation)
	assert.Equal(t, violation, receivePolicyViolation(t, next))
}

func TestPolicyDispatcherUnsubscribeRetriesTransientFailure(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1014)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	subID, ch, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)

	var calls int
	dispatcher.unsubscribe(subID, func(gotGroup GroupHandle, condition uint32) error {
		calls++
		assert.Equal(t, group.GetHandle(), gotGroup.GetHandle())
		assert.Equal(t, uint32(xidCondition), condition)
		if calls == 1 {
			return errors.New("temporary unregister failure")
		}
		return nil
	})

	require.Equal(t, 2, calls)
	select {
	case _, open := <-ch:
		require.False(t, open)
	default:
		t.Fatal("unsubscribe returned before closing the listener channel")
	}

	dispatcher.mu.Lock()
	assert.Empty(t, dispatcher.subscriptions)
	assert.Empty(t, dispatcher.registrations)
	assert.Empty(t, dispatcher.registeredByGroup)
	dispatcher.mu.Unlock()

	dispatcher.unsubscribe(subID, func(GroupHandle, uint32) error {
		calls++
		return nil
	})
	assert.Equal(t, 2, calls)
}

func TestPolicyDispatcherUnsubscribeStopsRetryAfterDisconnect(t *testing.T) {
	for _, test := range []struct {
		name      string
		firstErr  error
		retryErr  error
		wantCalls int
	}{
		{name: "uninitialized", firstErr: &Error{Code: DCGM_ST_UNINITIALIZED}, wantCalls: 1},
		{name: "disconnected", firstErr: &Error{Code: DCGM_ST_CONNECTION_NOT_VALID}, wantCalls: 1},
		{name: "disconnected after retry", firstErr: errors.New("temporary unregister failure"), retryErr: &Error{Code: DCGM_ST_CONNECTION_NOT_VALID}, wantCalls: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			dispatcher := newPolicyDispatcher()
			group := policyTestGroupHandle(1015)
			xidCondition, ok := policyConditionMask(XidPolicy)
			require.True(t, ok)

			subID, ch, registration := dispatcher.addSubscription(group, xidCondition, 1)
			require.NotNil(t, registration)

			var calls int
			dispatcher.unsubscribe(subID, func(gotGroup GroupHandle, condition uint32) error {
				calls++
				assert.Equal(t, group.GetHandle(), gotGroup.GetHandle())
				assert.Equal(t, uint32(xidCondition), condition)
				if calls == 1 {
					return test.firstErr
				}
				return test.retryErr
			})

			require.Equal(t, test.wantCalls, calls)
			select {
			case _, open := <-ch:
				require.False(t, open)
			default:
				t.Fatal("unsubscribe returned before closing the listener channel")
			}

			dispatcher.mu.Lock()
			assert.Empty(t, dispatcher.subscriptions)
			assert.Empty(t, dispatcher.registrations)
			assert.Empty(t, dispatcher.registeredByGroup)
			dispatcher.mu.Unlock()
		})
	}
}

func TestPolicyDispatcherUnsubscribeKeepsNativeRegistrationAfterRetryFailure(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1016)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	subID, closedChannel, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)

	var calls int
	dispatcher.unsubscribe(subID, func(gotGroup GroupHandle, condition uint32) error {
		calls++
		assert.Equal(t, group.GetHandle(), gotGroup.GetHandle())
		assert.Equal(t, uint32(xidCondition), condition)
		return errors.New("unregister unavailable")
	})

	require.Equal(t, 2, calls)
	select {
	case _, open := <-closedChannel:
		require.False(t, open)
	default:
		t.Fatal("unsubscribe returned before closing the listener channel")
	}

	dispatcher.mu.Lock()
	assert.Empty(t, dispatcher.subscriptions)
	assert.Equal(t, xidCondition, dispatcher.registeredByGroup[group.GetHandle()])
	assert.Contains(t, dispatcher.registrations, registration.id)
	dispatcher.mu.Unlock()

	_, newChannel, nextRegistration := dispatcher.addSubscription(group, xidCondition, 1)
	assert.Nil(t, nextRegistration)

	violation := PolicyViolation{Condition: XidPolicy, Data: XidPolicyCondition{ErrNum: 67}}
	dispatcher.deliver(registration.id, violation)
	assert.Equal(t, violation, receivePolicyViolation(t, newChannel))
}

func TestPolicyDispatcherRollbackSubscription(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1006)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	subID, ch, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)

	dispatcher.rollbackSubscription(subID, registration)

	_, channelOpen := <-ch
	assert.False(t, channelOpen)

	dispatcher.mu.Lock()
	assert.Empty(t, dispatcher.subscriptions)
	assert.Empty(t, dispatcher.registrations)
	assert.Empty(t, dispatcher.registeredByGroup)
	dispatcher.mu.Unlock()
}

func TestPolicyDispatcherDeliverUnknownCondition(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1007)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	_, ch, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)

	dispatcher.deliver(registration.id, PolicyViolation{Condition: PolicyCondition("unknown policy")})

	assertNoPolicyViolation(t, ch)
	assert.Equal(t, uint64(0), dispatcher.dropped())
}

func TestUnregisterErrorClearsLocalStateOnlyWhenRegistrationCannotBeLive(t *testing.T) {
	assert.True(t, unregisterErrorClearsLocalState(&Error{Code: -10}))
	assert.True(t, unregisterErrorClearsLocalState(&Error{Code: -21}))
	assert.False(t, unregisterErrorClearsLocalState(&Error{Code: -34}))
}

func TestPolicyReadNeedsDefaultSetupOnlyForMissingPolicyErrors(t *testing.T) {
	assert.True(t, policyReadNeedsDefaultSetup(&Error{Code: -31}))
	assert.True(t, policyReadNeedsDefaultSetup(&Error{Code: -5}))

	assert.False(t, policyReadNeedsDefaultSetup(&Error{Code: -8}))
	assert.False(t, policyReadNeedsDefaultSetup(&Error{Code: -21}))
	assert.False(t, policyReadNeedsDefaultSetup(assert.AnError))
}

func TestPolicyDispatcherDeliverDuringUnsubscribeRace(t *testing.T) {
	dispatcher := newPolicyDispatcher()
	group := policyTestGroupHandle(1008)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	subID, ch, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)

	violation := PolicyViolation{
		Condition: XidPolicy,
		Data:      XidPolicyCondition{ErrNum: 79},
	}

	start := make(chan struct{})
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for {
				select {
				case <-stop:
					return
				default:
					dispatcher.deliver(registration.id, violation)
				}
			}
		}()
	}

	close(start)
	time.Sleep(10 * time.Millisecond)

	closed, unregisters := dispatcher.removeSubscription(subID)
	require.Equal(t, ch, closed)
	require.Len(t, unregisters, 1)
	close(closed)

	close(stop)
	wg.Wait()
}

func TestPolicyConfigsForListenPreserveExistingThresholds(t *testing.T) {
	status := &PolicyStatus{
		Action:     PolicyActionGPUReset,
		Validation: PolicyValidationShort,
		Conditions: map[PolicyCondition]interface{}{
			ThermalPolicy: uint32(85),
		},
	}

	configs, needsUpdate := policyConfigsForListen(status, []PolicyCondition{ThermalPolicy, XidPolicy})

	require.True(t, needsUpdate)
	require.Len(t, configs, 2)
	assert.Equal(t, ThermalPolicy, configs[0].Condition)
	require.NotNil(t, configs[0].MaxTemperature)
	assert.Equal(t, uint32(85), *configs[0].MaxTemperature)
	require.NotNil(t, configs[0].Action)
	assert.Equal(t, PolicyActionGPUReset, *configs[0].Action)
	require.NotNil(t, configs[0].Validation)
	assert.Equal(t, PolicyValidationShort, *configs[0].Validation)
	assert.Equal(t, XidPolicy, configs[1].Condition)
}

func TestPolicyConfigsForListenNoopWhenRequestedConditionsExist(t *testing.T) {
	status := &PolicyStatus{
		Conditions: map[PolicyCondition]interface{}{
			XidPolicy: true,
		},
	}

	configs, needsUpdate := policyConfigsForListen(status, []PolicyCondition{XidPolicy})

	assert.False(t, needsUpdate)
	assert.Empty(t, configs)
}

func TestPolicyViolationDropCount(t *testing.T) {
	previousCallbacks := policyCallbacks
	dispatcher := newPolicyDispatcher()
	policyCallbacks = dispatcher
	t.Cleanup(func() {
		policyCallbacks = previousCallbacks
	})

	group := policyTestGroupHandle(1009)
	xidCondition, ok := policyConditionMask(XidPolicy)
	require.True(t, ok)

	_, ch, registration := dispatcher.addSubscription(group, xidCondition, 1)
	require.NotNil(t, registration)

	dispatcher.deliver(registration.id, PolicyViolation{Condition: XidPolicy})
	dispatcher.deliver(registration.id, PolicyViolation{Condition: XidPolicy})

	assert.Equal(t, uint64(1), PolicyViolationDropCount())
	_ = receivePolicyViolation(t, ch)
}

func TestPolicyConditionInfo(t *testing.T) {
	tests := []struct {
		name      string
		condition PolicyCondition
		wantOK    bool
	}{
		{"double-bit ECC", DbePolicy, true},
		{"PCIe", PCIePolicy, true},
		{"retired pages", MaxRtPgPolicy, true},
		{"thermal", ThermalPolicy, true},
		{"power", PowerPolicy, true},
		{"NVLink", NvlinkPolicy, true},
		{"XID", XidPolicy, true},
		{"unknown", PolicyCondition("unknown"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := policyConditionInfo(tt.condition)
			if ok != tt.wantOK {
				t.Fatalf("policyConditionInfo(%q) ok = %t, want %t", tt.condition, ok, tt.wantOK)
			}
			if want := policyConditionExpectedForTest(tt.condition); uint(got) != want {
				t.Fatalf("policyConditionInfo(%q) = %d, want %d", tt.condition, uint(got), want)
			}
		})
	}
}

func TestPolicyThresholdUint32(t *testing.T) {
	tests := []struct {
		name         string
		value        any
		defaultValue uint32
		want         uint32
	}{
		{"uint32", uint32(7), 99, 7},
		{"uint", uint(8), 99, 8},
		{"int", 9, 99, 9},
		{"int32", int32(10), 99, 10},
		{"int64", int64(11), 99, 11},
		{"negative int", -1, 99, 99},
		{"unsupported", "12", 99, 99},
		{"nil", nil, 99, 99},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := policyThresholdUint32(tt.value, tt.defaultValue); got != tt.want {
				t.Fatalf("policyThresholdUint32(%v, %d) = %d, want %d",
					tt.value, tt.defaultValue, got, tt.want)
			}
		})
	}
}

func policyTestGroupHandle(id uintptr) GroupHandle {
	var group GroupHandle
	group.SetHandle(id)
	return group
}

func receivePolicyViolation(t *testing.T, ch <-chan PolicyViolation) PolicyViolation {
	t.Helper()

	select {
	case violation, ok := <-ch:
		require.True(t, ok, "policy violation channel closed")
		return violation
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for policy violation")
		return PolicyViolation{}
	}
}

func assertNoPolicyViolation(t *testing.T, ch <-chan PolicyViolation) {
	t.Helper()

	select {
	case violation, ok := <-ch:
		if ok {
			t.Fatalf("unexpected policy violation: %+v", violation)
		}
	case <-time.After(50 * time.Millisecond):
	}
}

func TestPolicyTimestampPreservesNativeMicroseconds(t *testing.T) {
	const nativeTimestamp = 1_700_000_000_456_789
	got := createTimeStamp(nativeTimestamp)
	want := time.Unix(1_700_000_000, 456_789_000)
	require.True(t, got.Equal(want), "legacy policy timestamp = %s, want %s", got, want)
}

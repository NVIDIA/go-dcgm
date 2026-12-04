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

// nativeGroupInfoVersion3 is the packed value defined by dcgmGroupInfo_version3.
const nativeGroupInfoVersion3 = 0x03002108

func TestGetGroupInfoNativeSuccessThenRejection(t *testing.T) {
	original := handle
	t.Cleanup(func() { require.Equal(t, original, handle) })
	setupLinkedNativeFixture(t, dcgmHandle{handle: 0x12345678}, 1)
	requireNativeGroupInfo(t, GroupHandle{handle: 37})
	requireNativeGroupInfoError(t, GroupHandle{handle: 51}, DCGM_ST_NOT_CONFIGURED, "fixture group not found")
	requireNativeGroupInfo(t, GroupHandle{handle: 37})
}

func TestGetGroupInfoNativeRejectionThenSuccess(t *testing.T) {
	original := handle
	t.Cleanup(func() { require.Equal(t, original, handle) })
	setupLinkedNativeFixture(t, dcgmHandle{handle: 0x12345678}, 1)
	requireNativeGroupInfoError(t, GroupHandle{handle: 51}, DCGM_ST_NOT_CONFIGURED, "fixture group not found")
	requireNativeGroupInfo(t, GroupHandle{handle: 37})
	requireNativeGroupInfoError(t, GroupHandle{handle: 51}, DCGM_ST_NOT_CONFIGURED, "fixture group not found")
}

func TestGetGroupInfoNativeFixtureRejectsUnexpectedGroup(t *testing.T) {
	original := handle
	t.Cleanup(func() { require.Equal(t, original, handle) })
	setupLinkedNativeFixture(t, dcgmHandle{handle: 0x12345678}, 1)
	requireNativeGroupInfoError(t, GroupHandle{handle: 99}, DCGM_ST_BADPARAM, "fixture request mismatch")
}

func requireNativeGroupInfo(t *testing.T, group GroupHandle) {
	t.Helper()
	info, err := GetGroupInfo(group)
	require.NoError(t, err)
	require.Equal(t, &GroupInfo{
		Version:   nativeGroupInfoVersion3,
		GroupName: "fixture mixed group",
		EntityList: []GroupEntityPair{
			{EntityGroupId: FE_GPU, EntityId: 2},
			{EntityGroupId: FE_GPU, EntityId: 9},
			{EntityGroupId: FE_SWITCH, EntityId: 4},
		},
	}, info)
}

func requireNativeGroupInfoError(t *testing.T, group GroupHandle, code int, message string) {
	t.Helper()
	info, err := GetGroupInfo(group)
	require.Nil(t, info)
	var native *Error
	require.ErrorAs(t, err, &native)
	require.Equal(t, code, int(native.Code))
	require.Equal(t, message, native.Error())
}

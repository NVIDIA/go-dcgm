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
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNativeFieldCatalogLifecycle(t *testing.T) {
	require.Zero(t, FieldsInit())
	t.Cleanup(func() { require.Zero(t, FieldsTerm()) })

	temp := FieldMeta{
		FieldID: DCGM_FI_DEV_GPU_TEMP_CELSIUS, FieldType: byte(DCGM_FT_INT64),
		Size: 8, Tag: "gpu_temp", Scope: 1, EntityLevel: FE_GPU,
	}
	busID := FieldMeta{
		FieldID: DCGM_FI_DEV_PCI_BUS_ID, FieldType: byte(DCGM_FT_STRING),
		Tag: "pci_busid", Scope: 1, EntityLevel: FE_GPU,
	}
	meta, err := FieldGetByID(temp.FieldID)
	require.NoError(t, err)
	require.Equal(t, temp, meta)

	meta, err = FieldGetByID(DCGM_FI_DEV_GPU_TEMP_MARGIN_CELSIUS)
	require.ErrorIs(t, err, errors.ErrUnsupported)
	require.ErrorContains(t, err, "not supported by DCGM")
	require.Empty(t, meta)

	meta, err = FieldGetByID(65535)
	require.ErrorIs(t, err, errors.ErrUnsupported)
	require.ErrorContains(t, err, "not recognized by DCGM")
	require.Empty(t, meta)

	require.Equal(t, map[Short]FieldMeta{temp.FieldID: temp, busID.FieldID: busID}, GetAllSupportedFieldsMetadata())

	require.Zero(t, FieldsTerm())
	meta, err = FieldGetByID(temp.FieldID)
	require.Error(t, err)
	require.NotErrorIs(t, err, errors.ErrUnsupported)
	require.Empty(t, meta)
}

func TestNativeErrorMetadata(t *testing.T) {
	require.Equal(t, &ErrorMeta{
		ErrorID: DCGM_FR_PCI_REPLAY_RATE, MessageFormat: "GPU %u exceeds its PCIe replay threshold",
		Suggestion: "Check the PCIe link", Severity: DCGM_ERROR_MONITOR, Category: DCGM_FR_EC_HARDWARE_PCIE,
	}, GetErrorMeta(DCGM_FR_PCI_REPLAY_RATE))
	require.Equal(t, &ErrorMeta{
		ErrorID: DCGM_FR_OK, MessageFormat: "The operation completed successfully.",
	}, GetErrorMeta(DCGM_FR_OK))
	require.Nil(t, GetErrorMeta(DCGM_FR_UNRECOGNIZED))
	require.Nil(t, GetErrorMeta(DCGM_FR_ERROR_SENTINEL))
}

//go:build linux && cgo

/*
 * Copyright (c) 2026, NVIDIA CORPORATION.  All rights reserved.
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
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// TestGetDeviceInfoWithOps checks Device fields and read errors.
// It also checks that extra reads require a supported GPU with EntityStatusOk.
func TestGetDeviceInfoWithOps(t *testing.T) {
	stageErr := errors.New("stage failed")
	attrs := testDeviceAttributes()
	topology := []P2PLink{{GPU: 4}}

	supportedDevice := identityDeviceForTest(attrs, "Yes")
	supportedDevice.Topology = topology
	supportedDevice.CPUAffinity = "{0-7}"
	supportedDevice.CPUAffinityReading = okReading("{0-7}")
	supportedDevice.PCI.Bandwidth = 31504
	supportedDevice.PCI.MaxLinkGeneration = okReading(int64(4))
	supportedDevice.PCI.MaxLinkWidth = okReading(int64(16))

	tests := []deviceInfoTestCase{
		{name: "attribute failure", fail: "attributes", wantError: true},
		{name: "supported list failure", fail: "supported", wantError: true},
		{
			name:   "GPU absent from supported list",
			gpus:   []uint{4},
			status: EntityStatusOk,
			want:   identityDeviceForTest(attrs, "No"),
		},
		{
			name:   "non-OK status",
			gpus:   []uint{3},
			status: EntityStatusDisabled,
			want:   identityDeviceForTest(attrs, "No"),
		},
		{name: "affinity failure", fail: "affinity", gpus: []uint{3}, status: EntityStatusOk, wantError: true},
		{name: "topology failure", fail: "topology", gpus: []uint{3}, status: EntityStatusOk, wantError: true},
		{name: "PCIe link failure", fail: "link", gpus: []uint{3}, status: EntityStatusOk, wantError: true},
		{name: "success", gpus: []uint{3}, status: EntityStatusOk, want: supportedDevice},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := NewMockDeviceInfoOps(gomock.NewController(t))
			expectDeviceInfoReads(mock, tt, attrs, topology, stageErr)

			got, err := getDeviceInfoWithOps(mock, 3)
			if tt.wantError {
				require.ErrorIs(t, err, stageErr)
				require.Equal(t, Device{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

// testDeviceAttributes returns attributes with a real value in every field.
func testDeviceAttributes() deviceAttributes {
	return deviceAttributes{
		busID:   "00000000:31:00.0",
		uuid:    "GPU-test",
		power:   72,
		bar1:    32768,
		fbTotal: 23034,
		identifiers: DeviceIdentifiers{
			Brand:               "NVIDIA",
			Model:               "Test GPU",
			Serial:              "serial",
			Vbios:               "vbios",
			InforomImageVersion: "inforom",
			DriverVersion:       "driver",
		},
	}
}

// identityDeviceForTest builds the Device GetDeviceIdentity returns for
// attributes with a real value in every field.
func identityDeviceForTest(attrs deviceAttributes, supported string) Device {
	ids := attrs.identifiers
	ids.BrandReading = okReading(ids.Brand)
	ids.ModelReading = okReading(ids.Model)
	ids.SerialReading = okReading(ids.Serial)
	ids.VbiosReading = okReading(ids.Vbios)
	ids.InforomImageVersionReading = okReading(ids.InforomImageVersion)
	ids.DriverVersionReading = okReading(ids.DriverVersion)

	return Device{
		GPU:           3,
		DCGMSupported: supported,
		UUID:          attrs.uuid,
		Power:         attrs.power,
		PCI: PCIInfo{
			BusID:          attrs.busID,
			BAR1:           attrs.bar1,
			FBTotal:        attrs.fbTotal,
			BusIDReading:   okReading(attrs.busID),
			BAR1Reading:    okReading(attrs.bar1),
			FBTotalReading: okReading(attrs.fbTotal),
		},
		Identifiers:  ids,
		UUIDReading:  okReading(attrs.uuid),
		PowerReading: okReading(attrs.power),
	}
}

// okReading returns a Reading that holds a real value.
func okReading[T any](value T) Reading[T] {
	return Reading[T]{Value: value, State: ValueOK}
}

type deviceInfoTestCase struct {
	name      string
	fail      string
	gpus      []uint
	status    EntityStatus
	want      Device
	wantError bool
}

// expectDeviceInfoReads expects the reads up to the selected failure or the end
// of the successful path. Gomock fails if a later read runs after an error.
func expectDeviceInfoReads(
	mock *MockDeviceInfoOps, tt deviceInfoTestCase, attrs deviceAttributes, topology []P2PLink, stageErr error,
) {
	attributes := mock.EXPECT().readDeviceAttributes(uint(3))
	if tt.fail == "attributes" {
		attributes.Return(deviceAttributes{}, stageErr)
		return
	}
	attributes.Return(attrs, nil)

	supported := mock.EXPECT().getSupportedDevices().After(attributes)
	if tt.fail == "supported" {
		supported.Return(nil, stageErr)
		return
	}
	supported.Return(tt.gpus, nil)

	if !slices.Contains(tt.gpus, uint(3)) {
		return
	}
	status := mock.EXPECT().getGPUStatus(uint(3)).Return(tt.status).After(supported)
	if tt.status != EntityStatusOk {
		return
	}
	affinity := mock.EXPECT().getCPUAffinity(uint(3)).After(status)
	if tt.fail == "affinity" {
		affinity.Return(Reading[string]{}, stageErr)
		return
	}
	affinity.Return(okReading("{0-7}"), nil)

	links := mock.EXPECT().getDeviceTopology(uint(3)).After(affinity)
	if tt.fail == "topology" {
		links.Return(nil, stageErr)
		return
	}
	links.Return(topology, nil)

	link := mock.EXPECT().getPCIeLink(uint(3)).After(links)
	if tt.fail == "link" {
		link.Return(pcieLink{}, stageErr)
		return
	}
	link.Return(pcieLink{generation: okReading(int64(4)), width: okReading(int64(16))}, nil)
}

// discoveryNativeFake stands in for the native calls that GetDeviceInfo makes.
// It sends CPU affinity, topology and the PCIe link through the production
// helpers and records each call. It does not cover cgoAdapter's own wiring;
// TestNativeDeviceInfoReadsSupportedGPUFieldsLive checks that.
type discoveryNativeFake struct {
	gpuID uint
	attrs deviceAttributes
	// values holds each field's integer; statuses, when set, a field's read status.
	values   map[Short]int64
	statuses map[Short]int
	calls    []string
	reads    []liveReadRequest
}

// liveReadRequest records one call to entitiesGetLatestValues.
type liveReadRequest struct {
	entities []GroupEntityPair
	fields   []Short
	flags    uint
}

// readDeviceAttributes returns the fake's attributes and records the call.
func (f *discoveryNativeFake) readDeviceAttributes(uint) (deviceAttributes, error) {
	f.calls = append(f.calls, "readDeviceAttributes")
	return f.attrs, nil
}

// getSupportedDevices reports the fake GPU as supported and records the call.
func (f *discoveryNativeFake) getSupportedDevices() ([]uint, error) {
	f.calls = append(f.calls, "getSupportedDevices")
	return []uint{f.gpuID}, nil
}

// getGPUStatus reports the GPU as usable and records the call.
func (f *discoveryNativeFake) getGPUStatus(uint) EntityStatus {
	f.calls = append(f.calls, "getGPUStatus")
	return EntityStatusOk
}

// getCPUAffinity runs the production CPU affinity read against the fake.
func (f *discoveryNativeFake) getCPUAffinity(gpuID uint) (Reading[string], error) {
	return readCPUAffinity(f.entitiesGetLatestValues, gpuID)
}

// getDeviceTopology runs the production topology read against the fake.
func (f *discoveryNativeFake) getDeviceTopology(gpuID uint) ([]P2PLink, error) {
	return getDeviceTopologyWithOps(f, gpuID)
}

// getPCIeLink runs the production PCIe link read against the fake.
func (f *discoveryNativeFake) getPCIeLink(gpuID uint) (pcieLink, error) {
	return readPCIeLink(f.entitiesGetLatestValues, gpuID)
}

// readDeviceTopology reports a GPU with no peers and records the call.
func (f *discoveryNativeFake) readDeviceTopology(uint) ([]P2PLink, error) {
	f.calls = append(f.calls, "readDeviceTopology")
	return nil, nil
}

// entitiesGetLatestValues answers from the fake's integer values in request
// order and records the request.
func (f *discoveryNativeFake) entitiesGetLatestValues(entities []GroupEntityPair, fields []Short, flags uint) ([]FieldValue_v2, error) {
	f.calls = append(f.calls, "entitiesGetLatestValues")
	f.reads = append(f.reads, liveReadRequest{entities: entities, fields: fields, flags: flags})

	values := make([]FieldValue_v2, 0, len(entities)*len(fields))
	for _, entity := range entities {
		for _, field := range fields {
			value := testInt64FieldValueV2(entity.EntityId, field, f.values[field])
			value.Status = f.statuses[field]
			values = append(values, value)
		}
	}
	return values, nil
}

// TestGetDeviceInfoReadsDiscoveryFieldsLive checks the order of the reads
// GetDeviceInfo makes and that the CPU affinity and PCIe link helpers each
// make one live read for the GPU with the expected fields.
func TestGetDeviceInfoReadsDiscoveryFieldsLive(t *testing.T) {
	native := &discoveryNativeFake{
		gpuID: 3,
		attrs: testDeviceAttributes(),
		values: map[Short]int64{
			DCGM_FI_DEV_CPU_AFFINITY_0:      1,
			DCGM_FI_DEV_CPU_AFFINITY_1:      2,
			DCGM_FI_DEV_CPU_AFFINITY_2:      4,
			DCGM_FI_DEV_CPU_AFFINITY_3:      8,
			DCGM_FI_DEV_PCIE_MAX_LINK_GEN:   4,
			DCGM_FI_DEV_PCIE_MAX_LINK_WIDTH: 16,
		},
	}

	got, err := getDeviceInfoWithOps(native, 3)
	require.NoError(t, err)

	want := identityDeviceForTest(native.attrs, "Yes")
	want.CPUAffinity = "{0,65,130,195}"
	want.CPUAffinityReading = okReading("{0,65,130,195}")
	want.PCI.Bandwidth = 31504
	want.PCI.MaxLinkGeneration = okReading(int64(4))
	want.PCI.MaxLinkWidth = okReading(int64(16))
	require.Equal(t, want, got)
	require.Equal(t, []string{
		"readDeviceAttributes", "getSupportedDevices", "getGPUStatus",
		"entitiesGetLatestValues", "readDeviceTopology", "entitiesGetLatestValues",
	}, native.calls)

	gpu := []GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: 3}}
	require.Equal(t, []liveReadRequest{
		{entities: gpu, fields: cpuAffinityFieldsForTest(), flags: DCGM_FV_FLAG_LIVE_DATA},
		{entities: gpu, fields: pcieLinkFieldsForTest(), flags: DCGM_FV_FLAG_LIVE_DATA},
	}, native.reads)
}

// TestGetDeviceInfoReportsGuestVGPUMarkersAsStates checks, from the caller's
// side, a guest vGPU whose PCIe link, CPU affinity and serial DCGM reports as
// not supported. GetDeviceInfo returns the device with
// no error, each Reading says NotSupported, and the legacy fields keep their
// documented values.
func TestGetDeviceInfoReportsGuestVGPUMarkersAsStates(t *testing.T) {
	attrs := testDeviceAttributes()
	attrs.identifiers.Serial = DCGM_FT_STR_NOT_SUPPORTED
	attrs.power = uint(DCGM_FT_INT32_NOT_SUPPORTED)
	notSupported := DCGM_FT_INT64_NOT_SUPPORTED
	native := &discoveryNativeFake{
		gpuID: 3,
		attrs: attrs,
		values: map[Short]int64{
			DCGM_FI_DEV_CPU_AFFINITY_0:      notSupported,
			DCGM_FI_DEV_CPU_AFFINITY_1:      notSupported,
			DCGM_FI_DEV_CPU_AFFINITY_2:      notSupported,
			DCGM_FI_DEV_CPU_AFFINITY_3:      notSupported,
			DCGM_FI_DEV_PCIE_MAX_LINK_GEN:   notSupported,
			DCGM_FI_DEV_PCIE_MAX_LINK_WIDTH: notSupported,
		},
	}

	got, err := getDeviceInfoWithOps(native, 3)
	require.NoError(t, err)

	unsupported := ValueNotSupported
	require.Equal(t, "Yes", got.DCGMSupported)
	require.Equal(t, Reading[string]{State: unsupported}, got.CPUAffinityReading)
	require.Equal(t, Reading[int64]{State: unsupported}, got.PCI.MaxLinkGeneration)
	require.Equal(t, Reading[int64]{State: unsupported}, got.PCI.MaxLinkWidth)
	require.Equal(t, Reading[string]{State: unsupported}, got.Identifiers.SerialReading)
	require.Equal(t, Reading[uint]{State: unsupported}, got.PowerReading)
	require.Equal(t, okReading("GPU-test"), got.UUIDReading)

	require.Equal(t, "N/A", got.CPUAffinity)
	require.Zero(t, got.PCI.Bandwidth)
	require.Equal(t, DCGM_FT_STR_NOT_SUPPORTED, got.Identifiers.Serial)
}

// TestGetDeviceIdentityReadsAttributesOnly checks that the identity lookup
// reads no CPU affinity, topology or PCIe link, and leaves those Blank.
func TestGetDeviceIdentityReadsAttributesOnly(t *testing.T) {
	native := &discoveryNativeFake{gpuID: 3, attrs: testDeviceAttributes()}

	got, supported, err := getDeviceIdentityWithOps(native, 3)
	require.NoError(t, err)

	require.True(t, supported)
	require.Equal(t, identityDeviceForTest(native.attrs, "Yes"), got)
	require.Equal(t, []string{"readDeviceAttributes", "getSupportedDevices", "getGPUStatus"}, native.calls)
	require.Equal(t, ValueBlank, got.CPUAffinityReading.State)
	require.Equal(t, ValueBlank, got.PCI.MaxLinkGeneration.State)
	require.Nil(t, got.Topology)
}

// TestGetDeviceInfoReportsFieldStatusesAsStates checks, from the caller's
// side, that a live read whose field status marks a value unavailable gives
// that state with no error: one CPU affinity word not supported makes the
// affinity NotSupported, and each PCIe link field keeps its own state.
func TestGetDeviceInfoReportsFieldStatusesAsStates(t *testing.T) {
	native := &discoveryNativeFake{
		gpuID: 3,
		attrs: testDeviceAttributes(),
		values: map[Short]int64{
			DCGM_FI_DEV_CPU_AFFINITY_0: 0xff,
			DCGM_FI_DEV_CPU_AFFINITY_1: 0,
			DCGM_FI_DEV_CPU_AFFINITY_2: 0,
			DCGM_FI_DEV_CPU_AFFINITY_3: 0,
		},
		statuses: map[Short]int{
			DCGM_FI_DEV_CPU_AFFINITY_2:      DCGM_ST_NOT_SUPPORTED,
			DCGM_FI_DEV_PCIE_MAX_LINK_GEN:   DCGM_ST_NO_PERMISSION,
			DCGM_FI_DEV_PCIE_MAX_LINK_WIDTH: DCGM_ST_NO_DATA,
		},
	}

	got, err := getDeviceInfoWithOps(native, 3)
	require.NoError(t, err)

	require.Equal(t, Reading[string]{State: ValueNotSupported}, got.CPUAffinityReading)
	require.Equal(t, "N/A", got.CPUAffinity)
	require.Equal(t, Reading[int64]{State: ValueNotPermissioned}, got.PCI.MaxLinkGeneration)
	require.Equal(t, Reading[int64]{State: ValueBlank}, got.PCI.MaxLinkWidth)
	require.Zero(t, got.PCI.Bandwidth)
}

// TestGetDeviceIdentityReportsAttributeStates checks every device attribute
// under every DCGM marker, and an attribute DCGM did not fill: each Reading
// gives the state, and each deprecated raw field keeps the raw value.
func TestGetDeviceIdentityReportsAttributeStates(t *testing.T) {
	for _, tc := range []struct {
		name   string
		text   string
		number uint
		want   ValueState
	}{
		{name: "blank", text: DCGM_FT_STR_BLANK, number: uint(DCGM_FT_INT32_BLANK), want: ValueBlank},
		{name: "not found", text: DCGM_FT_STR_NOT_FOUND, number: uint(DCGM_FT_INT32_NOT_FOUND), want: ValueNotFound},
		{name: "not supported", text: DCGM_FT_STR_NOT_SUPPORTED, number: uint(DCGM_FT_INT32_NOT_SUPPORTED), want: ValueNotSupported},
		{name: "not permitted", text: DCGM_FT_STR_NOT_PERMISSIONED, number: uint(DCGM_FT_INT32_NOT_PERMISSIONED), want: ValueNotPermissioned},
		{name: "not filled", want: ValueBlank},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attrs := deviceAttributes{
				busID:   tc.text,
				uuid:    tc.text,
				power:   tc.number,
				bar1:    tc.number,
				fbTotal: tc.number,
				identifiers: DeviceIdentifiers{
					Brand:               tc.text,
					Model:               tc.text,
					Serial:              tc.text,
					Vbios:               tc.text,
					InforomImageVersion: tc.text,
					DriverVersion:       tc.text,
				},
			}

			got, supported, err := getDeviceIdentityWithOps(&discoveryNativeFake{gpuID: 3, attrs: attrs}, 3)
			require.NoError(t, err)
			require.True(t, supported)

			text := Reading[string]{State: tc.want}
			number := Reading[uint]{State: tc.want}
			ids := got.Identifiers
			for _, reading := range []Reading[string]{
				got.UUIDReading, got.PCI.BusIDReading, ids.BrandReading, ids.ModelReading,
				ids.SerialReading, ids.VbiosReading, ids.InforomImageVersionReading, ids.DriverVersionReading,
			} {
				require.Equal(t, text, reading)
			}
			for _, reading := range []Reading[uint]{got.PowerReading, got.PCI.BAR1Reading, got.PCI.FBTotalReading} {
				require.Equal(t, number, reading)
			}

			require.Equal(t, tc.text, got.UUID)
			require.Equal(t, tc.text, ids.Serial)
			require.Equal(t, tc.number, got.Power)
			require.Equal(t, tc.number, got.PCI.FBTotal)
		})
	}
}

// TestReadPCIeLink checks the live request, the readings, the legacy
// bandwidth for each PCIe generation, and that a failed read is wrapped.
func TestReadPCIeLink(t *testing.T) {
	readErr := errors.New("read failed")
	fields := pcieLinkFieldsForTest()
	for _, tt := range []struct {
		name          string
		generation    int64
		width         int64
		readErr       error
		wantBandwidth int64
	}{
		{name: "generation 1", generation: 1, width: 16, wantBandwidth: 4000},
		{name: "generation 2", generation: 2, width: 8, wantBandwidth: 4000},
		{name: "generation 3", generation: 3, width: 16, wantBandwidth: 15760},
		{name: "generation 4", generation: 4, width: 16, wantBandwidth: 31504},
		{name: "generation 5 is past the legacy table", generation: 5, width: 16, wantBandwidth: 0},
		{name: "read failure", readErr: readErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reads := 0
			got, err := readPCIeLink(func(entities []GroupEntityPair, requested []Short, flags uint) ([]FieldValue_v2, error) {
				reads++
				require.Equal(t, []GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: 3}}, entities)
				require.Equal(t, fields, requested)
				require.Equal(t, DCGM_FV_FLAG_LIVE_DATA, flags)
				if tt.readErr != nil {
					return nil, tt.readErr
				}
				return derivedInt64Samples(3, fields, tt.generation, tt.width), nil
			}, 3)

			require.Equal(t, 1, reads)
			if tt.readErr != nil {
				require.ErrorIs(t, err, readErr)
				require.EqualError(t, err, "get PCIe link for GPU 3: read failed")
				require.Equal(t, pcieLink{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, okReading(tt.generation), got.generation)
			require.Equal(t, okReading(tt.width), got.width)
			require.Equal(t, tt.wantBandwidth, got.bandwidth())
		})
	}
}

// TestReadCPUAffinity checks the live request, bitmask formatting, and
// that a failed read is wrapped.
func TestReadCPUAffinity(t *testing.T) {
	readErr := errors.New("read failed")
	fields := cpuAffinityFieldsForTest()
	tests := []struct {
		name    string
		readErr error
		values  []int64
		want    string
	}{
		{name: "read failure", readErr: readErr},
		{
			name:   "formats words across the complete affinity mask",
			values: []int64{1<<0 | 1<<3, 1, -1 << 63, 1 << 1},
			want:   "{0,3,64,191,193}",
		},
		{
			name:   "preserves a mask overlapping the numeric blank range",
			values: []int64{0x7fffffffffffffff, 0, 0, 0},
			want:   "{0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34,35,36,37,38,39,40,41,42,43,44,45,46,47,48,49,50,51,52,53,54,55,56,57,58,59,60,61,62}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reads := 0
			got, err := readCPUAffinity(func(entities []GroupEntityPair, requested []Short, flags uint) ([]FieldValue_v2, error) {
				reads++
				require.Equal(t, []GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: 5}}, entities)
				require.Equal(t, fields, requested)
				require.Equal(t, DCGM_FV_FLAG_LIVE_DATA, flags)
				if tt.readErr != nil {
					return nil, tt.readErr
				}
				return derivedInt64Samples(5, fields, tt.values...), nil
			}, 5)

			require.Equal(t, 1, reads)
			if tt.readErr != nil {
				require.ErrorIs(t, err, readErr)
				require.EqualError(t, err, "get CPU affinity for GPU 5: read failed")
				require.Equal(t, Reading[string]{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, okReading(tt.want), got)
		})
	}
}

// TestLiveReadsReportEachMarkerAsAState checks, for every DCGM 64-bit marker
// and every field status that marks a value unavailable, that the CPU
// affinity and PCIe link reads return the matching state with no error.
func TestLiveReadsReportEachMarkerAsAState(t *testing.T) {
	markers := []struct {
		value int64
		want  ValueState
	}{
		{DCGM_FT_INT64_BLANK, ValueBlank},
		{DCGM_FT_INT64_NOT_FOUND, ValueNotFound},
		{DCGM_FT_INT64_NOT_SUPPORTED, ValueNotSupported},
		{DCGM_FT_INT64_NOT_PERMISSIONED, ValueNotPermissioned},
	}
	for _, marker := range markers {
		t.Run(marker.want.String()+" marker", func(t *testing.T) {
			read := func(_ []GroupEntityPair, fields []Short, _ uint) ([]FieldValue_v2, error) {
				integers := slices.Repeat([]int64{marker.value}, len(fields))
				return derivedInt64Samples(5, fields, integers...), nil
			}
			requireLiveReadStates(t, read, marker.want)
		})
	}

	statuses := []struct {
		status int
		want   ValueState
	}{
		{DCGM_ST_NO_DATA, ValueBlank},
		{DCGM_ST_UNKNOWN_FIELD, ValueNotFound},
		{DCGM_ST_NOT_SUPPORTED, ValueNotSupported},
		{DCGM_ST_NO_PERMISSION, ValueNotPermissioned},
	}
	for _, status := range statuses {
		t.Run(fmt.Sprintf("field status %d", status.status), func(t *testing.T) {
			read := func(_ []GroupEntityPair, fields []Short, _ uint) ([]FieldValue_v2, error) {
				values := derivedInt64Samples(5, fields, slices.Repeat([]int64{1}, len(fields))...)
				for i := range values {
					values[i].Status = status.status
				}
				return values, nil
			}
			requireLiveReadStates(t, read, status.want)
		})
	}

	t.Run("one CPU affinity word not supported", func(t *testing.T) {
		read := func(_ []GroupEntityPair, fields []Short, _ uint) ([]FieldValue_v2, error) {
			values := derivedInt64Samples(5, fields, slices.Repeat([]int64{1}, len(fields))...)
			values[3].Status = DCGM_ST_NOT_SUPPORTED
			return values, nil
		}
		affinity, err := readCPUAffinity(read, 5)
		require.NoError(t, err)
		require.Equal(t, Reading[string]{State: ValueNotSupported}, affinity)
	})
}

// requireLiveReadStates checks that the CPU affinity and both PCIe link
// fields read with the wanted state and no error.
func requireLiveReadStates(t *testing.T, read latestValuesReader, want ValueState) {
	t.Helper()

	affinity, err := readCPUAffinity(read, 5)
	require.NoError(t, err)
	require.Equal(t, Reading[string]{State: want}, affinity)

	link, err := readPCIeLink(read, 5)
	require.NoError(t, err)
	require.Equal(t, Reading[int64]{State: want}, link.generation)
	require.Equal(t, Reading[int64]{State: want}, link.width)
	require.Zero(t, link.bandwidth())
}

// TestDerivedFieldsValidateRequiredSamples checks that each read validates fields
// by ID, GPU, status and type before interpreting the values.
func TestDerivedFieldsValidateRequiredSamples(t *testing.T) {
	for _, affinity := range []bool{false, true} {
		for _, shape := range []string{
			"missing", "wrong GPU", "wrong type", "failed", "blank marker in one word", "out of order",
		} {
			t.Run(pick(affinity, "CPU affinity/", "PCIe link/")+shape, func(t *testing.T) {
				checkRequiredDerivedSample(t, affinity, shape)
			})
		}
	}
}

// checkRequiredDerivedSample runs one read against a response with one
// property changed and checks the result or error.
func checkRequiredDerivedSample(t *testing.T, affinity bool, shape string) {
	t.Helper()
	fields := pcieLinkFieldsForTest()
	integers := []int64{4, 16}
	if affinity {
		fields = cpuAffinityFieldsForTest()
		integers = []int64{1, 2, 4, 8}
	}
	values := requiredSampleWithShape(derivedInt64Samples(5, fields, integers...), shape)
	read := func([]GroupEntityPair, []Short, uint) ([]FieldValue_v2, error) { return values, nil }
	var got, want any
	var err error
	if affinity {
		got, err = readCPUAffinity(read, 5)
		want = okReading("{0,65,130,195}")
	} else {
		got, err = readPCIeLink(read, 5)
		want = pcieLink{generation: okReading(int64(4)), width: okReading(int64(16))}
	}

	switch shape {
	case "out of order":
		require.NoError(t, err)
		require.Equal(t, want, got)
		return
	case "blank marker in one word":
		// A marker's bit pattern in one word can be part of a real CPU affinity
		// mask; in a PCIe link field it marks that field unavailable, so the
		// derived bandwidth is unknown rather than a failed read.
		require.NoError(t, err)
		if affinity {
			want = okReading("{4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34,35,36,37,38,39,40,41,42,43,44,45,46,47,48,49,50,51,52,53,54,55,56,57,58,59,60,61,62,65,130,195}")
		} else {
			want = pcieLink{generation: Reading[int64]{State: ValueBlank}, width: okReading(int64(16))}
		}
		require.Equal(t, want, got)
		return
	}

	require.Error(t, err)
	if affinity {
		require.Equal(t, Reading[string]{}, got)
	} else {
		require.Equal(t, pcieLink{}, got)
	}

	switch shape {
	case "missing", "wrong GPU":
		require.ErrorContains(t, err, "was not returned by DCGM")
	case "wrong type":
		require.EqualError(t, err, fmt.Sprintf("get %s for GPU 5: field %d: expected an integer value",
			pick(affinity, "CPU affinity", "PCIe link"), fields[0]))
	case "failed":
		var native *Error
		require.ErrorAs(t, err, &native)
		require.Equal(t, DCGM_ST_GENERIC_ERROR, int(native.Code))
	default:
		t.Fatalf("unchecked shape %q", shape)
	}
}

// requiredSampleWithShape changes one property of a valid response for each case.
func requiredSampleWithShape(values []FieldValue_v2, shape string) []FieldValue_v2 {
	switch shape {
	case "missing":
		values = values[:1]
	case "wrong GPU":
		values[0].EntityID++
	case "wrong type":
		values[0].FieldType = DCGM_FT_STRING
	case "failed":
		values[0].Status = DCGM_ST_GENERIC_ERROR
	case "blank marker in one word":
		values[0] = testInt64FieldValueV2(values[0].EntityID, values[0].FieldID, DCGM_FT_INT64_BLANK)
	case "out of order":
		slices.Reverse(values)
	}
	return values
}

// derivedInt64Samples builds one integer value per field for a GPU, in field order.
func derivedInt64Samples(gpuID uint, fields []Short, integers ...int64) []FieldValue_v2 {
	values := make([]FieldValue_v2, len(integers))
	for i, value := range integers {
		values[i] = testInt64FieldValueV2(gpuID, fields[i], value)
	}
	return values
}

// testInt64FieldValueV2 builds a successful integer field value for a GPU.
func testInt64FieldValueV2(gpuID uint, field Short, value int64) FieldValue_v2 {
	fieldValue := FieldValue_v2{EntityGroupId: FE_GPU, EntityID: gpuID, FieldID: field, FieldType: DCGM_FT_INT64}
	copy(fieldValue.Value[:], int64Bytes(value))
	return fieldValue
}

// cpuAffinityFieldsForTest lists the CPU affinity fields in request order.
func cpuAffinityFieldsForTest() []Short {
	return []Short{DCGM_FI_DEV_CPU_AFFINITY_0, DCGM_FI_DEV_CPU_AFFINITY_1, DCGM_FI_DEV_CPU_AFFINITY_2, DCGM_FI_DEV_CPU_AFFINITY_3}
}

// pcieLinkFieldsForTest lists the PCIe link fields in request order.
func pcieLinkFieldsForTest() []Short {
	return []Short{DCGM_FI_DEV_PCIE_MAX_LINK_GEN, DCGM_FI_DEV_PCIE_MAX_LINK_WIDTH}
}

// TestSupportedDevicesFromNative checks supported-device conversion at valid native count boundaries.
func TestSupportedDevicesFromNative(t *testing.T) {
	got, err := supportedDevicesFromValuesForTest(nil, 0)
	require.NoError(t, err)
	require.Empty(t, got)

	got, err = supportedDevicesFromValuesForTest([]uint{2, 7, 11}, 3)
	require.NoError(t, err)
	require.Equal(t, []uint{2, 7, 11}, got)

	capacity := supportedDeviceCapacityForTest()
	deviceIDs := make([]uint, capacity)
	for i := range deviceIDs {
		deviceIDs[i] = uint(i + 1)
	}
	got, err = supportedDevicesFromValuesForTest(deviceIDs, capacity)
	require.NoError(t, err)
	require.Equal(t, deviceIDs, got)
}

// TestSupportedDevicesFromNativeRejectsInvalidCounts checks negative and oversized native counts.
func TestSupportedDevicesFromNativeRejectsInvalidCounts(t *testing.T) {
	capacity := supportedDeviceCapacityForTest()
	for _, count := range []int{-1, capacity + 1} {
		t.Run(fmt.Sprintf("reported count %d", count), func(t *testing.T) {
			got, err := supportedDevicesFromValuesForTest(nil, count)
			require.Nil(t, got)
			require.EqualError(t, err, fmt.Sprintf("invalid supported GPU count %d, expected 0 through %d", count, capacity))
		})
	}
}

// TestEntityGroupEntitiesFromNative checks entity conversion at valid native count boundaries.
func TestEntityGroupEntitiesFromNative(t *testing.T) {
	got, err := entityGroupEntitiesFromValuesForTest(nil, 0)
	require.NoError(t, err)
	require.Empty(t, got)

	got, err = entityGroupEntitiesFromValuesForTest([]uint{4, 8, 15}, 3)
	require.NoError(t, err)
	require.Equal(t, []uint{4, 8, 15}, got)

	capacity := entityGroupCapacityForTest()
	entityIDs := make([]uint, capacity)
	for i := range entityIDs {
		entityIDs[i] = uint(i + 1)
	}
	got, err = entityGroupEntitiesFromValuesForTest(entityIDs, capacity)
	require.NoError(t, err)
	require.Equal(t, entityIDs, got)
}

// TestEntityGroupEntitiesFromNativeLargeResponse checks a response larger than DCGM_GROUP_MAX_ENTITIES_V2 (1,024 entities).
func TestEntityGroupEntitiesFromNativeLargeResponse(t *testing.T) {
	const entityCount = 2048
	require.GreaterOrEqual(t, entityGroupCapacityForTest(), entityCount)

	entityIDs := make([]uint, entityCount)
	for i := range entityIDs {
		entityIDs[i] = uint(i + 100)
	}
	got, err := entityGroupEntitiesFromValuesForTest(entityIDs, entityCount)
	require.NoError(t, err)
	require.Len(t, got, entityCount)
	require.Equal(t, entityIDs, got)
}

// TestEntityGroupEntitiesFromNativeRejectsInvalidCounts checks negative and oversized native counts.
func TestEntityGroupEntitiesFromNativeRejectsInvalidCounts(t *testing.T) {
	capacity := entityGroupCapacityForTest()
	for _, count := range []int{-1, capacity + 1} {
		t.Run(fmt.Sprintf("reported count %d", count), func(t *testing.T) {
			got, err := entityGroupEntitiesFromValuesForTest(nil, count)
			require.Nil(t, got)
			require.EqualError(t, err, fmt.Sprintf("invalid entity count %d, expected 0 through %d", count, capacity))
		})
	}
}

// TestNvLinkP2PStatusFromNative checks native link-matrix conversion and its maximum valid size.
func TestNvLinkP2PStatusFromNative(t *testing.T) {
	statuses := [][]Link_State{
		{Link_State(0), Link_State(1)},
		{Link_State(2), Link_State(3)},
	}
	got, err := nvLinkP2PStatusFromValuesForTest(statuses, 2)
	require.NoError(t, err)
	require.Equal(t, NvLinkP2PStatus{numGpus: 2, Gpus: statuses}, got)

	capacity := nvLinkGPUCapacityForTest()
	got, err = nvLinkP2PStatusFromValuesForTest(nil, uint(capacity))
	require.NoError(t, err)
	require.Equal(t, uint(capacity), got.numGpus)
	require.Len(t, got.Gpus, capacity)
	for _, row := range got.Gpus {
		require.Len(t, row, capacity)
	}
}

// TestNvLinkP2PStatusFromNativeRejectsInvalidCounts checks oversized native GPU counts.
func TestNvLinkP2PStatusFromNativeRejectsInvalidCounts(t *testing.T) {
	capacity := nvLinkGPUCapacityForTest()
	for _, count := range []uint{uint(capacity + 1), uint(^uint32(0))} {
		t.Run(fmt.Sprintf("reported count %d", count), func(t *testing.T) {
			got, err := nvLinkP2PStatusFromValuesForTest(nil, count)
			require.Equal(t, NvLinkP2PStatus{}, got)
			require.EqualError(t, err, fmt.Sprintf("invalid NVLink GPU count %d, expected 0 through %d", count, capacity))
		})
	}
}

// TestDeviceAttributesFromNative checks conversion of every Device field sourced from native attributes.
func TestDeviceAttributesFromNative(t *testing.T) {
	want := deviceAttributes{
		busID:   "00000000:17:00.0",
		uuid:    "GPU-device-info-test",
		power:   325,
		bar1:    65536,
		fbTotal: 81920,
		identifiers: DeviceIdentifiers{
			Brand:               "NVIDIA",
			Model:               "Test GPU",
			Serial:              "serial-17",
			Vbios:               "vbios-17",
			InforomImageVersion: "inforom-17",
			DriverVersion:       "driver-17",
		},
	}

	require.Equal(t, want, deviceAttributesFromValuesForTest(want))
}

// TestDeviceMemoryCapacity checks valid MiB values, that an unavailable
// capacity becomes the 32-bit marker for its state, and that out-of-range
// capacities are errors.
func TestDeviceMemoryCapacity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		capacity  liveInt64
		want      int64
		wantError string
	}{
		{name: "zero", capacity: liveInt64{state: ValueOK}},
		{name: "MiB", capacity: liveInt64{value: 8192, state: ValueOK}, want: 8192},
		{name: "largest legacy capacity", capacity: liveInt64{value: math.MaxUint32, state: ValueOK}, want: math.MaxUint32},
		{name: "blank marker", capacity: liveInt64{value: DCGM_FT_INT64_BLANK, state: ValueOK}, want: DCGM_FT_INT32_BLANK},
		{name: "not supported marker", capacity: liveInt64{value: DCGM_FT_INT64_NOT_SUPPORTED, state: ValueOK}, want: DCGM_FT_INT32_NOT_SUPPORTED},
		{name: "not permitted status", capacity: liveInt64{state: ValueNotPermissioned}, want: DCGM_FT_INT32_NOT_PERMISSIONED},
		{name: "negative", capacity: liveInt64{value: -1, state: ValueOK}, wantError: "out of range"},
		{name: "overflow", capacity: liveInt64{value: math.MaxUint32 + 1, state: ValueOK}, wantError: "out of range"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			capacity, err := deviceMemoryCapacity(tc.capacity, DCGM_FI_DEV_FB_TOTAL)
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				require.Zero(t, capacity)
				return
			}
			require.NoError(t, err)
			require.EqualValues(t, tc.want, capacity)
		})
	}
}

// TestReadLegacyDeviceMemoryFields checks the field request and what the fallback writes.
func TestReadLegacyDeviceMemoryFields(t *testing.T) {
	queryErr := errors.New("cannot read fields")
	bar1, framebuffer := DCGM_FI_DEV_BAR1_TOTAL, DCGM_FI_DEV_FB_TOTAL
	capacities := map[Short]int64{bar1: 256, framebuffer: 8192}
	for _, tc := range []struct {
		name                      string
		bar1, framebuffer         uint
		fields                    []Short
		reply                     string
		wantBAR1, wantFramebuffer uint
	}{
		{name: "both absent", fields: []Short{bar1, framebuffer}, wantBAR1: 256, wantFramebuffer: 8192},
		{name: "BAR1 absent", framebuffer: 8192, fields: []Short{bar1}, wantBAR1: 256, wantFramebuffer: 8192},
		{name: "framebuffer absent", bar1: 256, fields: []Short{framebuffer}, wantBAR1: 256, wantFramebuffer: 8192},
		{name: "query failed", fields: []Short{bar1, framebuffer}, reply: "transport"},
		{name: "missing value", fields: []Short{bar1, framebuffer}, reply: "short"},
		{name: "wrong GPU", fields: []Short{bar1, framebuffer}, reply: "wrong GPU"},
		{name: "wrong type", fields: []Short{bar1, framebuffer}, reply: "wrong type"},
		{name: "failed status", fields: []Short{bar1, framebuffer}, reply: "failed status"},
		{
			name: "not permitted status", fields: []Short{bar1, framebuffer}, reply: "not permitted status",
			wantBAR1: uint(DCGM_FT_INT32_NOT_PERMISSIONED), wantFramebuffer: 8192,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attrs := deviceAttributes{bar1: tc.bar1, fbTotal: tc.framebuffer}
			err := readLegacyDeviceMemoryFields(7, &attrs, func(entities []GroupEntityPair, fields []Short, flags uint) ([]FieldValue_v2, error) {
				require.Equal(t, []GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: 7}}, entities)
				require.Equal(t, tc.fields, fields)
				require.Equal(t, DCGM_FV_FLAG_LIVE_DATA, flags)

				values := make([]FieldValue_v2, len(fields))
				for i, field := range fields {
					values[i] = FieldValue_v2{FieldID: field, EntityGroupId: FE_GPU, EntityID: 7, FieldType: DCGM_FT_INT64}
					_, err := binary.Encode(values[i].Value[:], binary.NativeEndian, capacities[field])
					require.NoError(t, err)
				}
				switch tc.reply {
				case "transport":
					return nil, queryErr
				case "short":
					return values[:1], nil
				case "wrong GPU":
					values[0].EntityID = 8
				case "wrong type":
					values[0].FieldType = DCGM_FT_DOUBLE
				case "failed status":
					values[0].Status = DCGM_ST_GENERIC_ERROR
				case "not permitted status":
					values[0].Status = DCGM_ST_NO_PERMISSION
				}
				return values, nil
			})

			switch tc.reply {
			case "", "not permitted status":
				require.NoError(t, err)
			case "transport":
				require.ErrorIs(t, err, queryErr)
			case "short", "wrong GPU":
				require.ErrorContains(t, err, "was not returned by DCGM")
			case "wrong type":
				require.ErrorContains(t, err, "expected an integer value")
			case "failed status":
				var native *Error
				require.ErrorAs(t, err, &native)
				require.EqualValues(t, DCGM_ST_GENERIC_ERROR, native.Code)
				require.ErrorContains(t, err, "read memory fields")
			}
			require.Equal(t, tc.wantBAR1, attrs.bar1)
			require.Equal(t, tc.wantFramebuffer, attrs.fbTotal)
		})
	}
}

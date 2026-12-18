package dcgm

/*
#include "dcgm_agent.h"
#include "dcgm_structs.h"
*/
import "C"

import (
	"fmt"
	"math"
	"slices"
	"unsafe"

	"github.com/bits-and-blooms/bitset"
)

// PCIInfo contains PCI bus related information for a GPU device.
// Each Reading field says whether DCGM returned a real value or a marker
// such as NotSupported.
type PCIInfo struct {
	// BusID is the raw PCI bus ID, including any DCGM marker text.
	//
	// Deprecated: legacy raw value; use BusIDReading. Kept for v1 compatibility.
	BusID string
	// BAR1 is the raw BAR1 size in MiB, including any DCGM marker value.
	//
	// Deprecated: legacy raw value; use BAR1Reading. Kept for v1 compatibility.
	BAR1 uint
	// FBTotal is the raw frame buffer size in MiB, including any DCGM marker value.
	//
	// Deprecated: legacy raw value; use FBTotalReading. Kept for v1 compatibility.
	FBTotal uint
	// Bandwidth is the maximum PCIe bandwidth in MB/s, derived from a table
	// that stops at PCIe Gen 4. It is 0 when the link generation or width is
	// unavailable, or the generation is newer than Gen 4.
	//
	// Deprecated: legacy derived value; use MaxLinkGeneration and
	// MaxLinkWidth. Kept for v1 compatibility.
	Bandwidth int64

	// BusIDReading is the PCI bus ID.
	BusIDReading Reading[string]
	// BAR1Reading is the BAR1 size in MiB.
	BAR1Reading Reading[uint]
	// FBTotalReading is the frame buffer size in MiB.
	FBTotalReading Reading[uint]
	// MaxLinkGeneration is the maximum PCIe link generation, such as 5.
	// GetDeviceInfo reads it only for supported GPUs; otherwise it is Blank.
	MaxLinkGeneration Reading[int64]
	// MaxLinkWidth is the maximum PCIe link width in lanes, such as 16.
	// GetDeviceInfo reads it only for supported GPUs; otherwise it is Blank.
	MaxLinkWidth Reading[int64]
}

// DeviceIdentifiers contains various identification information for a GPU
// device. The raw string fields keep DCGM's marker text, such as
// "<<<NOT_SUPPORTED>>>"; the Reading fields give the state instead.
type DeviceIdentifiers struct {
	// Deprecated: legacy raw value; use BrandReading. Kept for v1 compatibility.
	Brand string
	// Deprecated: legacy raw value; use ModelReading. Kept for v1 compatibility.
	Model string
	// Deprecated: legacy raw value; use SerialReading. Kept for v1 compatibility.
	Serial string
	// Deprecated: legacy raw value; use VbiosReading. Kept for v1 compatibility.
	Vbios string
	// Deprecated: legacy raw value; use InforomImageVersionReading. Kept for v1 compatibility.
	InforomImageVersion string
	// Deprecated: legacy raw value; use DriverVersionReading. Kept for v1 compatibility.
	DriverVersion string

	BrandReading               Reading[string]
	ModelReading               Reading[string]
	SerialReading              Reading[string]
	VbiosReading               Reading[string]
	InforomImageVersionReading Reading[string]
	DriverVersionReading       Reading[string]
}

// Device represents a GPU device and its properties.
type Device struct {
	GPU           uint
	DCGMSupported string
	// UUID is the raw GPU UUID, including any DCGM marker text.
	//
	// Deprecated: legacy raw value; use UUIDReading. Kept for v1 compatibility.
	UUID string
	// Power is the raw default power limit in W, including any DCGM marker value.
	//
	// Deprecated: legacy raw value; use PowerReading. Kept for v1 compatibility.
	Power       uint
	PCI         PCIInfo
	Identifiers DeviceIdentifiers
	Topology    []P2PLink
	// CPUAffinity is the CPU set closest to the GPU, such as "{0-7}". It is
	// "N/A" when DCGM reports the affinity as unavailable, and empty when it
	// was not read.
	//
	// Deprecated: legacy raw value; use CPUAffinityReading. Kept for v1 compatibility.
	CPUAffinity string

	// UUIDReading is the GPU UUID.
	UUIDReading Reading[string]
	// PowerReading is the default power limit in W.
	PowerReading Reading[uint]
	// CPUAffinityReading is the CPU set closest to the GPU, such as "{0-7}".
	// GetDeviceInfo reads it only for supported GPUs; otherwise it is Blank.
	CPUAffinityReading Reading[string]
}

// NvLinkP2PStatus reports peer-to-peer availability between GPUs.
type NvLinkP2PStatus struct {
	numGpus uint

	// Gpus holds the native dcgmNvLinkGpuP2PStatus_t values in the
	// historical Link_State type. Zero means peer access is available.
	// Other values are DCGM peer-access status codes. Use the LS_* constants
	// with NvLinkStatus.State, which reports physical link state.
	Gpus [][]Link_State
}

// getAllDeviceCount counts all GPUs on the system
func getAllDeviceCount() (gpuCount uint, err error) {
	var (
		gpuIDList [C.DCGM_MAX_NUM_DEVICES]C.uint
		count     C.int
	)

	result := C.dcgmGetAllDevices(handle.handle, &gpuIDList[0], &count)
	if err = errorString(result); err != nil {
		return gpuCount, fmt.Errorf("error getting devices count: %w", err)
	}
	if err = validateNativeCount(int(count), len(gpuIDList), "device"); err != nil {
		return gpuCount, fmt.Errorf("error getting devices count: %w", err)
	}
	gpuCount = uint(count)
	return
}

// getEntityGroupEntities returns the entity IDs in one native entity group.
func getEntityGroupEntities(entityGroup Field_Entity_Group) ([]uint, error) {
	var err error
	var pEntities [C.DCGM_ENTITY_GROUP_ENTITIES_MAX]C.uint
	count := C.int(len(pEntities))

	result := C.dcgmGetEntityGroupEntities(handle.handle, C.dcgm_field_entity_group_t(entityGroup), &pEntities[0], &count, 0)
	if err = errorString(result); err != nil {
		return nil, fmt.Errorf("error getting entity count: %w", err)
	}

	return entityGroupEntitiesFromNative(&pEntities, count)
}

// entityGroupEntitiesFromNative validates and copies native entity IDs into Go-owned memory.
func entityGroupEntitiesFromNative(pEntities *[C.DCGM_ENTITY_GROUP_ENTITIES_MAX]C.uint, count C.int) ([]uint, error) {
	entityCount := int(count)
	if err := validateNativeCount(entityCount, len(pEntities), "entity"); err != nil {
		return nil, err
	}

	entities := make([]uint, entityCount)
	for i := 0; i < entityCount; i++ {
		entities[i] = uint(pEntities[i])
	}
	return entities, nil
}

// getSupportedDevices returns DCGM supported GPUs
func getSupportedDevices() (gpus []uint, err error) {
	return cgoAdapter{}.getSupportedDevices()
}

// getSupportedDevices queries DCGM for GPU IDs supported by the current session.
func (cgoAdapter) getSupportedDevices() (gpus []uint, err error) {
	var gpuIDList [C.DCGM_MAX_NUM_DEVICES]C.uint
	var count C.int

	result := C.dcgmGetAllSupportedDevices(handle.handle, &gpuIDList[0], &count)
	if err := errorString(result); err != nil {
		return gpus, err
	}

	return supportedDevicesFromNative(&gpuIDList, count)
}

// supportedDevicesFromNative validates and copies supported GPU IDs into Go-owned memory.
func supportedDevicesFromNative(gpuIDList *[C.DCGM_MAX_NUM_DEVICES]C.uint, count C.int) ([]uint, error) {
	numGPUs := int(count)
	if err := validateNativeCount(numGPUs, len(gpuIDList), "supported GPU"); err != nil {
		return nil, err
	}

	gpus := make([]uint, numGPUs)
	for i := 0; i < numGPUs; i++ {
		gpus[i] = uint(gpuIDList[i])
	}
	return gpus, nil
}

// validateNativeCount rejects negative counts and counts larger than a native fixed array.
func validateNativeCount(count, capacity int, description string) error {
	if count < 0 || count > capacity {
		return fmt.Errorf("invalid %s count %d, expected 0 through %d", description, count, capacity)
	}
	return nil
}

// latestValuesReader reads field values for entities, as dcgmEntitiesGetLatestValues does.
type latestValuesReader func([]GroupEntityPair, []Short, uint) ([]FieldValue_v2, error)

// liveInt64 is one integer field from a live read. state is the state from
// the field's read status. value is the raw integer, set only when state is
// ValueOK; it can still be one of DCGM's markers.
type liveInt64 struct {
	value int64
	state ValueState
}

// reading returns the field as a Reading, taking its state from the read
// status first and then from DCGM's 64-bit markers.
func (field liveInt64) reading() Reading[int64] {
	if field.state != ValueOK {
		return Reading[int64]{State: field.state}
	}
	return int64Reading(field.value)
}

// pcieLink is a GPU's maximum PCIe link generation and width.
type pcieLink struct {
	generation Reading[int64]
	width      Reading[int64]
}

// getPCIeLink reads a GPU's maximum PCIe link using the native adapter.
func (api cgoAdapter) getPCIeLink(gpuID uint) (pcieLink, error) {
	return readPCIeLink(api.entitiesGetLatestValues, gpuID)
}

// readPCIeLink reads the maximum PCIe link generation and width. A marker,
// such as NotSupported on a vGPU, gives that state with no error; a failed
// or malformed read is an error.
func readPCIeLink(read latestValuesReader, gpuID uint) (pcieLink, error) {
	fields := []Short{C.DCGM_FI_DEV_PCIE_MAX_LINK_GEN, C.DCGM_FI_DEV_PCIE_MAX_LINK_WIDTH}
	integers, err := readLiveGPUFields(read, gpuID, fields, "PCIe link")
	if err != nil {
		return pcieLink{}, err
	}

	return pcieLink{generation: integers[0].reading(), width: integers[1].reading()}, nil
}

// bandwidth derives the legacy PCIe bandwidth in megabytes per second. It is
// 0 when either reading is unavailable.
func (link pcieLink) bandwidth() int64 {
	if !link.generation.OK() || !link.width.OK() {
		return 0
	}

	return pcieBandwidth(link.generation.Value, link.width.Value)
}

// pcieBandwidth converts a PCIe generation and lane width into megabytes per
// second. Generations newer than Gen 4 give 0.
func pcieBandwidth(generation, width int64) int64 {
	perLane := map[int64]int64{
		1: 250, // MB/s
		2: 500,
		3: 985,
		4: 1969,
	}
	return perLane[generation] * width
}

// getCPUAffinity formats a GPU's CPU affinity using the native adapter.
func (api cgoAdapter) getCPUAffinity(gpuID uint) (Reading[string], error) {
	return readCPUAffinity(api.entitiesGetLatestValues, gpuID)
}

// readCPUAffinity reads the four CPU affinity words and formats them as
// a CPU set such as "{0-7}". When DCGM reports the affinity as unavailable,
// for example NotSupported on a vGPU, it returns that state with no error,
// because that is a property of the GPU, not a failed read. A failed or
// malformed read is an error.
func readCPUAffinity(read latestValuesReader, gpuID uint) (Reading[string], error) {
	fields := []Short{
		C.DCGM_FI_DEV_CPU_AFFINITY_0,
		C.DCGM_FI_DEV_CPU_AFFINITY_1,
		C.DCGM_FI_DEV_CPU_AFFINITY_2,
		C.DCGM_FI_DEV_CPU_AFFINITY_3,
	}
	integers, err := readLiveGPUFields(read, gpuID, fields, "CPU affinity")
	if err != nil {
		return Reading[string]{}, err
	}

	// A word DCGM could not read makes the whole affinity unavailable.
	unread := slices.IndexFunc(integers, func(word liveInt64) bool {
		return word.state != ValueOK
	})
	if unread >= 0 {
		return Reading[string]{State: integers[unread].state}, nil
	}

	// DCGM reports an unavailable affinity by writing the same marker into
	// every word. A single word can still hold a marker's bit pattern as part
	// of a real mask, so only the all-words case means unavailable.
	first := integers[0].value
	allSame := !slices.ContainsFunc(integers, func(word liveInt64) bool {
		return word.value != first
	})
	if state := Int64State(first); state != ValueOK && allSame {
		return Reading[string]{State: state}, nil
	}

	bits := make([]uint64, len(integers))
	for i, word := range integers {
		bits[i] = uint64(word.value)
	}

	return readingOf(bitset.From(bits).String(), ValueOK), nil
}

// legacyCPUAffinity returns the deprecated CPUAffinity text for an affinity
// that GetDeviceInfo read: the CPU set, or "N/A" when DCGM reported it
// unavailable.
func legacyCPUAffinity(affinity Reading[string]) string {
	if affinity.OK() {
		return affinity.Value
	}
	return "N/A"
}

// readLiveGPUFields reads integer fields for one GPU straight from the driver
// with DCGM_FV_FLAG_LIVE_DATA. It creates no watch, so it does not wait for
// DCGM to refresh every watched field. Values come back in the order of fields.
func readLiveGPUFields(read latestValuesReader, gpuID uint, fields []Short, operation string) ([]liveInt64, error) {
	entities := []GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: gpuID}}
	values, err := read(entities, fields, DCGM_FV_FLAG_LIVE_DATA)
	if err != nil {
		return nil, fmt.Errorf("get %s for GPU %d: %w", operation, gpuID, err)
	}

	integers, err := requiredInt64Values(values, gpuID, fields)
	if err != nil {
		return nil, fmt.Errorf("get %s for GPU %d: %w", operation, gpuID, err)
	}
	return integers, nil
}

// requiredInt64Values finds each field's value for the GPU and checks its
// status and type. A field status that marks the value unavailable, such as
// DCGM_ST_NOT_SUPPORTED, gives that state; a status that means the read
// failed is an error. It does not interpret the integer bit patterns.
func requiredInt64Values(values []FieldValue_v2, gpuID uint, fields []Short) ([]liveInt64, error) {
	result := make([]liveInt64, len(fields))
	for i, field := range fields {
		index := slices.IndexFunc(values, func(value FieldValue_v2) bool {
			return value.FieldID == field && value.EntityGroupId == FE_GPU && value.EntityID == gpuID
		})
		if index < 0 {
			return nil, fmt.Errorf("field %d was not returned by DCGM", field)
		}

		value := &values[index]
		state, known := fieldStatusState(value.Status)
		if !known {
			return nil, fmt.Errorf("read field %d: %w", field, fieldStatusError(value.Status))
		}
		if state != ValueOK {
			result[i] = liveInt64{state: state}
			continue
		}
		if value.FieldType != DCGM_FT_INT64 {
			return nil, fmt.Errorf("field %d: expected an integer value", field)
		}
		result[i] = liveInt64{value: value.Int64(), state: ValueOK}
	}
	return result, nil
}

// getDeviceInfo assembles GPU details using the production native adapter.
func getDeviceInfo(gpuID uint) (Device, error) {
	return getDeviceInfoWithOps(cgoAdapter{}, gpuID)
}

// readDeviceAttributes converts native GPU attributes into values used to build a Device.
func (api cgoAdapter) readDeviceAttributes(gpuID uint) (deviceAttributes, error) {
	var device C.dcgmDeviceAttributes_v3
	device.version = makeVersion3(unsafe.Sizeof(device))

	result := C.dcgmGetDeviceAttributes(handle.handle, C.uint(gpuID), (*C.dcgmDeviceAttributes_t)(unsafe.Pointer(&device)))
	if err := errorString(result); err != nil {
		return deviceAttributes{}, err
	}

	attrs := deviceAttributesFromNative(&device)
	if attrs.bar1 == 0 || attrs.fbTotal == 0 {
		if err := api.readLegacyDeviceMemory(gpuID, &attrs); err != nil {
			return deviceAttributes{}, fmt.Errorf("get memory capacities for GPU %d: %w", gpuID, err)
		}
	}
	return attrs, nil
}

// readLegacyDeviceMemory reads missing capacities from a 4.6.1 hostengine.
// The 4.8.0 client uses newer fields to fill device attributes and reports
// zeros when the older hostengine does not recognize those fields.
func (api cgoAdapter) readLegacyDeviceMemory(gpuID uint, attrs *deviceAttributes) error {
	mux.Lock()
	defer mux.Unlock()

	if !usesLegacyDeviceMemory() {
		return nil
	}

	// Keep the live read in the same DCGM session as the version checks.
	return readLegacyDeviceMemoryFields(gpuID, attrs, api.entitiesGetLatestValues)
}

// readLegacyDeviceMemoryFields fills the missing capacities from one live field read.
func readLegacyDeviceMemoryFields(gpuID uint, attrs *deviceAttributes, read latestValuesReader) error {
	var fields []Short
	var capacities []*uint
	if attrs.bar1 == 0 {
		fields = append(fields, DCGM_FI_DEV_BAR1_TOTAL)
		capacities = append(capacities, &attrs.bar1)
	}
	if attrs.fbTotal == 0 {
		fields = append(fields, DCGM_FI_DEV_FB_TOTAL)
		capacities = append(capacities, &attrs.fbTotal)
	}
	values, err := read(
		[]GroupEntityPair{{EntityGroupId: FE_GPU, EntityId: gpuID}}, fields, DCGM_FV_FLAG_LIVE_DATA,
	)
	if err != nil {
		return err
	}

	integers, err := requiredInt64Values(values, gpuID, fields)
	if err != nil {
		return fmt.Errorf("read memory fields: %w", err)
	}

	for i, field := range fields {
		capacity, err := deviceMemoryCapacity(integers[i], field)
		if err != nil {
			return err
		}
		*capacities[i] = capacity
	}
	return nil
}

// deviceMemoryCapacity converts a legacy memory field in MiB to the value the
// 32-bit device attributes hold. An unavailable value becomes DCGM's 32-bit
// marker for its state, as the device attributes report it. A value outside
// 32 bits is an error.
func deviceMemoryCapacity(capacity liveInt64, field Short) (uint, error) {
	reading := capacity.reading()
	if !reading.OK() {
		return uint(int32Marker(reading.State)), nil
	}

	mib := reading.Value
	if mib < 0 || mib > math.MaxUint32 {
		return 0, fmt.Errorf("memory field %d: capacity %d MiB out of range", field, mib)
	}
	return uint(mib), nil
}

// usesLegacyDeviceMemory reports whether the client and hostengine need the
// legacy memory fields. The caller holds mux.
func usesLegacyDeviceMemory() bool {
	client, err := versionInfo()
	if err != nil {
		return false
	}
	clientVersion, known := runtimeVersion(client)
	if !known || clientVersion != [3]uint64{4, 8, 0} {
		return false
	}
	peer, err := hostengineVersionInfo()
	if err != nil {
		return false
	}
	peerVersion, known := runtimeVersion(peer)
	return known && peerVersion == [3]uint64{4, 6, 1}
}

// deviceAttributesFromNative converts native GPU attributes into Go-owned values.
func deviceAttributesFromNative(device *C.dcgmDeviceAttributes_v3) deviceAttributes {
	return deviceAttributes{
		busID:   *stringPtr(&device.identifiers.pciBusId[0]),
		uuid:    *stringPtr(&device.identifiers.uuid[0]),
		power:   *uintPtr(device.powerLimits.defaultPowerLimit),
		bar1:    *uintPtr(device.memoryUsage.bar1Total),
		fbTotal: *uintPtr(device.memoryUsage.fbTotal),
		identifiers: DeviceIdentifiers{
			Brand:               *stringPtr(&device.identifiers.brandName[0]),
			Model:               *stringPtr(&device.identifiers.deviceName[0]),
			Serial:              *stringPtr(&device.identifiers.serial[0]),
			Vbios:               *stringPtr(&device.identifiers.vbios[0]),
			InforomImageVersion: *stringPtr(&device.identifiers.inforomImageVersion[0]),
			DriverVersion:       *stringPtr(&device.identifiers.driverVersion[0]),
		},
	}
}

// getDeviceIdentityWithOps builds a Device from GPU attributes alone and
// reports whether DCGM supports the GPU and it is usable (EntityStatusOk).
func getDeviceIdentityWithOps(api deviceInfoOps, gpuID uint) (device Device, supported bool, err error) {
	attrs, err := api.readDeviceAttributes(gpuID)
	if err != nil {
		return Device{}, false, err
	}

	gpus, err := api.getSupportedDevices()
	if err != nil {
		return Device{}, false, err
	}

	supported = slices.Contains(gpus, gpuID) && api.getGPUStatus(gpuID) == EntityStatusOk
	supportedText := "No"
	if supported {
		supportedText = "Yes"
	}

	return Device{
		GPU:           gpuID,
		DCGMSupported: supportedText,
		UUID:          attrs.uuid,
		Power:         attrs.power,
		PCI: PCIInfo{
			BusID:          attrs.busID,
			BAR1:           attrs.bar1,
			FBTotal:        attrs.fbTotal,
			BusIDReading:   attributeString(attrs.busID),
			BAR1Reading:    attributeNumber(attrs.bar1),
			FBTotalReading: attributeNumber(attrs.fbTotal),
		},
		Identifiers:  identifiersWithReadings(attrs.identifiers),
		UUIDReading:  attributeString(attrs.uuid),
		PowerReading: attributeNumber(attrs.power),
	}, supported, nil
}

// identifiersWithReadings fills each identifier's Reading from its raw string.
func identifiersWithReadings(ids DeviceIdentifiers) DeviceIdentifiers {
	ids.BrandReading = attributeString(ids.Brand)
	ids.ModelReading = attributeString(ids.Model)
	ids.SerialReading = attributeString(ids.Serial)
	ids.VbiosReading = attributeString(ids.Vbios)
	ids.InforomImageVersionReading = attributeString(ids.InforomImageVersion)
	ids.DriverVersionReading = attributeString(ids.DriverVersion)
	return ids
}

// attributeString reads a device attribute string with its state. DCGM
// leaves an attribute it did not fill empty, for example when the client and
// hostengine versions differ, so an empty string is Blank, not a real value.
func attributeString(value string) Reading[string] {
	if value == "" {
		return Reading[string]{}
	}
	return stringReading(value)
}

// attributeNumber reads a 32-bit device attribute number, such as the power
// limit or a memory size, with its state. No GPU has a 0 W power limit or
// 0 MiB of memory, so 0 means DCGM did not fill the attribute and is Blank.
func attributeNumber(value uint) Reading[uint] {
	if value == 0 {
		return Reading[uint]{}
	}
	return uint32Reading(value)
}

// getDeviceInfoWithOps builds a Device from GPU attributes, and for a
// supported GPU with EntityStatusOk also reads CPU affinity, topology, and
// the PCIe link. A marker in any of these is a state, not an error; a failed
// or malformed read is returned as an error.
func getDeviceInfoWithOps(api deviceInfoOps, gpuID uint) (Device, error) {
	device, supported, err := getDeviceIdentityWithOps(api, gpuID)
	if err != nil {
		return Device{}, err
	}
	if !supported {
		return device, nil
	}

	affinity, err := api.getCPUAffinity(gpuID)
	if err != nil {
		return Device{}, err
	}
	topology, err := api.getDeviceTopology(gpuID)
	if err != nil {
		return Device{}, err
	}
	link, err := api.getPCIeLink(gpuID)
	if err != nil {
		return Device{}, err
	}

	device.CPUAffinityReading = affinity
	device.CPUAffinity = legacyCPUAffinity(affinity)
	device.Topology = topology
	device.PCI.MaxLinkGeneration = link.generation
	device.PCI.MaxLinkWidth = link.width
	device.PCI.Bandwidth = link.bandwidth()
	return device, nil
}

// getDeviceIdentity reads a GPU's identity using the production native adapter.
func getDeviceIdentity(gpuID uint) (Device, error) {
	device, _, err := getDeviceIdentityWithOps(cgoAdapter{}, gpuID)
	return device, err
}

// getNvLinkP2PStatus reads and converts the native GPU-to-GPU link matrix.
func getNvLinkP2PStatus() (NvLinkP2PStatus, error) {
	var linkStatus C.dcgmNvLinkP2PStatus_v1
	linkStatus.version = makeVersion1(unsafe.Sizeof(linkStatus))

	result := C.dcgmGetNvLinkP2PStatus(handle.handle, &linkStatus)
	if result == C.DCGM_ST_NOT_SUPPORTED {
		return NvLinkP2PStatus{}, nil
	}

	if result != C.DCGM_ST_OK {
		return NvLinkP2PStatus{}, &Error{msg: dcgmErrorText(result), Code: result}
	}

	return nvLinkP2PStatusFromNative(&linkStatus)
}

// nvLinkP2PStatusFromNative validates and converts a native GPU-to-GPU link matrix.
func nvLinkP2PStatusFromNative(linkStatus *C.dcgmNvLinkP2PStatus_v1) (NvLinkP2PStatus, error) {
	numGPUs := int(linkStatus.numGpus)
	if err := validateNativeCount(numGPUs, len(linkStatus.gpus), "NVLink GPU"); err != nil {
		return NvLinkP2PStatus{}, err
	}

	links := make([][]Link_State, numGPUs)
	for i := range links {
		links[i] = make([]Link_State, numGPUs)
	}

	for i := 0; i < numGPUs; i++ {
		for j := 0; j < numGPUs; j++ {
			links[i][j] = Link_State(linkStatus.gpus[i].linkStatus[j])
		}
	}

	return NvLinkP2PStatus{
		numGpus: uint(numGPUs),
		Gpus:    links,
	}, nil
}

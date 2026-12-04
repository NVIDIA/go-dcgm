package dcgm

/*
#include <stdbool.h>
#include "dcgm_agent.h"
#include "dcgm_structs.h"
#include "dcgm_test_apis.h"
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"time"
	"unicode"
	"unsafe"
)

const (
	// defaultUpdateFreq specifies the default update frequency in microseconds
	defaultUpdateFreq = 30000000 // usec

	// defaultMaxKeepAge specifies the default maximum age to keep samples in seconds
	defaultMaxKeepAge = 0 // sec

	// defaultMaxKeepSamples specifies the default number of samples to keep
	defaultMaxKeepSamples = 1

	// maxFieldValueHistorySamples bounds the memory used by one direct
	// field-history request.
	maxFieldValueHistorySamples = 1024

	// maxWatchFieldValueSamples is the largest sample count that can be passed
	// to DCGM's 32-bit C API without changing its value.
	maxWatchFieldValueSamples = math.MaxInt32

	// poolCapacityThreshold defines the threshold above which we don't use the pool.
	// For very large requests, it's better to allocate directly rather than grow pool slices.
	// This is set at 2x DCGM_MAX_FIELD_IDS_PER_FIELD_GROUP to accommodate typical use cases.
	// Beyond this threshold (~1 MB per allocation), we bypass the pool entirely.
	poolCapacityThreshold = 256
)

// FieldMeta represents metadata about a DCGM field, including its identifier,
// type, size, and other attributes. This struct is used to describe the
// characteristics and properties of fields that can be monitored or queried
// through DCGM.
type FieldMeta struct {
	FieldID     Short              // Unique identifier for the field
	FieldType   byte               // Type of the field (e.g., integer, float, string)
	Size        byte               // Size of the field in bytes
	Tag         string             // Human-readable tag/name for the field
	Scope       int                // Scope of the field
	NvmlFieldID int                // Corresponding NVML field identifier
	EntityLevel Field_Entity_Group // Entity level/group this field belongs to
}

// FieldHandle represents a handle to a DCGM field group
type FieldHandle struct{ handle C.dcgmFieldGrp_t }

// SetHandle sets the internal DCGM field group handle to the provided value
func (f *FieldHandle) SetHandle(val uintptr) {
	f.handle = C.dcgmGpuGrp_t(val)
}

// GetHandle returns the internal DCGM field group handle as a uintptr
func (f *FieldHandle) GetHandle() uintptr {
	return uintptr(f.handle)
}

// FieldGroupCreate creates a new field group with the specified fields.
// fieldsGroupName is the name for the new group.
// fields is a non-empty slice of field IDs to include in the group.
// Returns the field group handle and any error encountered.
//
// Important: Field groups must be destroyed using FieldGroupDestroy when no longer
// needed to prevent resource leaks in the DCGM library.
//
// Example:
//
//	fieldGroup, err := dcgm.FieldGroupCreate("myFields", []dcgm.Short{dcgm.DCGM_FI_DEV_POWER_USAGE})
//	if err != nil {
//	    return err
//	}
//	defer dcgm.FieldGroupDestroy(fieldGroup)
//
//	// Use the field group...
func FieldGroupCreate(fieldsGroupName string, fields []Short) (fieldsId FieldHandle, err error) {
	return cgoAdapter{}.fieldGroupCreate(fieldsGroupName, fields)
}

// fieldGroupCreate creates a native field group from a non-empty list of field IDs.
func (cgoAdapter) fieldGroupCreate(fieldsGroupName string, fields []Short) (fieldsId FieldHandle, err error) {
	if len(fields) == 0 {
		return fieldsId, errors.New("at least one field must be provided")
	}

	var fieldsGroup C.dcgmFieldGrp_t
	cfields := make([]C.ushort, len(fields))
	for i, f := range fields {
		cfields[i] = C.ushort(f)
	}

	groupName := C.CString(fieldsGroupName)
	defer freeCString(groupName)

	result := C.dcgmFieldGroupCreate(handle.handle, C.int(len(fields)), &cfields[0], groupName, &fieldsGroup)
	if err = errorString(result); err != nil {
		return fieldsId, fmt.Errorf("error creating DCGM fields group: %w", err)
	}

	fieldsId = FieldHandle{fieldsGroup}
	return fieldsId, err
}

// FieldGroupDestroy destroys a previously created field group.
// Returns an error if the group cannot be destroyed.
func FieldGroupDestroy(fieldsGroup FieldHandle) (err error) {
	return cgoAdapter{}.fieldGroupDestroy(fieldsGroup)
}

// fieldGroupDestroy releases a native field group owned by the caller.
func (cgoAdapter) fieldGroupDestroy(fieldsGroup FieldHandle) (err error) {
	result := C.dcgmFieldGroupDestroy(handle.handle, fieldsGroup.handle)
	if err = errorString(result); err != nil {
		err = fmt.Errorf("error destroying DCGM fields group: %w", err)
	}

	return err
}

// WatchFields starts monitoring the specified fields for a GPU.
// gpuId is the ID of the GPU to monitor.
// fieldsGroup is the handle of the field group to watch.
// groupName is a name for the watch group.
// Returns a group handle and any error encountered.
func WatchFields(gpuID uint, fieldsGroup FieldHandle, groupName string) (groupId GroupHandle, err error) {
	return cgoAdapter{}.watchFields(gpuID, fieldsGroup, groupName)
}

// watchFields sets up a GPU field watch using the production native adapter.
func (api cgoAdapter) watchFields(gpuID uint, fieldsGroup FieldHandle, groupName string) (GroupHandle, error) {
	return watchFieldsWithOps(api, gpuID, fieldsGroup, groupName)
}

// watchFieldsWithOps creates and refreshes a field watch, destroying its GPU group on failure.
func watchFieldsWithOps(api watchGroupOps, gpuID uint, fieldsGroup FieldHandle, groupName string) (groupId GroupHandle, err error) {
	group, err := api.createGroup(groupName, false)
	if err != nil {
		return groupId, err
	}
	defer func() {
		if err != nil {
			if cleanupErr := api.destroyGroup(group); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("destroy watch group: %w", cleanupErr))
			}
		}
	}()

	err = api.addToGroup(group, gpuID)
	if err != nil {
		return groupId, err
	}

	err = api.watchFieldsNative(fieldsGroup, group, defaultUpdateFreq, defaultMaxKeepAge, defaultMaxKeepSamples)
	if err != nil {
		return groupId, err
	}

	err = api.updateAllFields()
	if err != nil {
		return groupId, fmt.Errorf("error refreshing watched fields: %w", err)
	}
	return group, nil
}

// WatchFieldsWithGroupEx starts monitoring fields with custom parameters.
// fieldsGroup is the handle of the field group to watch.
// group is the group handle to associate with the watch.
// updateFreq is the update frequency in microseconds.
// maxKeepAge is the maximum age of samples to keep in seconds.
// maxKeepSamples is the maximum number of samples to keep.
// After adding the watch, it calls UpdateAllFields and waits for that update.
// It returns an error if the watch fails, or a wrapped refresh error if the
// refresh fails; the watch stays in place in that case. To add many watches,
// use WatchFieldsWithGroupExNoRefresh.
// A failed watch wraps *Error. DCGM 4.8 rejects
// profiling and GPM update frequencies below 100,000 microseconds (10 Hz)
// with DCGM_ST_WATCH_FREQUENCY.
func WatchFieldsWithGroupEx(
	fieldsGroup FieldHandle, group GroupHandle, updateFreq int64, maxKeepAge float64, maxKeepSamples int32,
) error {
	return watchFieldsWithGroupExWithOps(cgoAdapter{}, fieldsGroup, group, updateFreq, maxKeepAge, maxKeepSamples)
}

// watchFieldsWithGroupExWithOps adds a group watch through api, then asks DCGM
// to update all watched fields and waits for it. A failed watch returns its
// error unchanged and skips the refresh.
func watchFieldsWithGroupExWithOps(
	api watchGroupOps, fieldsGroup FieldHandle, group GroupHandle, updateFreq int64, maxKeepAge float64, maxKeepSamples int32,
) error {
	if err := api.watchFieldsNative(fieldsGroup, group, updateFreq, maxKeepAge, maxKeepSamples); err != nil {
		return err
	}

	if err := api.updateAllFields(); err != nil {
		return fmt.Errorf("error refreshing watched fields: %w", err)
	}
	return nil
}

// WatchFieldsWithGroupExNoRefresh starts watching fields like
// WatchFieldsWithGroupEx, but does not call UpdateAllFields afterwards. Use it
// when adding many watches: each forced refresh waits for one DCGM update pass,
// and every pass walks all the watches DCGM holds.
//
// When the call adds a watch on an entity and field that DCGM has not sampled
// before, DCGM updates the fields it samples itself once and waits for that
// update before returning. Fields that DCGM modules push, such as profiling
// fields on GPUs without GPM, NVSwitch fields and CPU fields, get their first
// value when the module pushes it. A field another watcher already samples keeps
// its current value until its next update is due. After that, DCGM updates the
// fields every updateFreq microseconds in auto operation mode; in manual mode,
// call UpdateAllFields.
//
// The host engine does this in DcgmHostEngineHandler::WatchFieldGroup. The note
// in dcgm_agent.h that the first update waits for the next update cycle is older
// than this behavior.
func WatchFieldsWithGroupExNoRefresh(
	fieldsGroup FieldHandle, group GroupHandle, updateFreq int64, maxKeepAge float64, maxKeepSamples int32,
) error {
	return watchFieldsWithGroupExNoRefreshWithOps(cgoAdapter{}, fieldsGroup, group, updateFreq, maxKeepAge, maxKeepSamples)
}

// watchFieldsWithGroupExNoRefreshWithOps adds a group watch through api and
// does not refresh the watched fields.
func watchFieldsWithGroupExNoRefreshWithOps(
	api watchGroupOps, fieldsGroup FieldHandle, group GroupHandle, updateFreq int64, maxKeepAge float64, maxKeepSamples int32,
) error {
	return api.watchFieldsNative(fieldsGroup, group, updateFreq, maxKeepAge, maxKeepSamples)
}

// watchFieldsNative adds a native field watch only; refreshing the values is up
// to the caller.
func (cgoAdapter) watchFieldsNative(fieldsGroup FieldHandle, group GroupHandle, updateFreq int64, maxKeepAge float64, maxKeepSamples int32) error {
	return watchFieldsWithCalls(cgoAdapter{}, fieldsGroup, group, updateFreq, maxKeepAge, maxKeepSamples)
}

// watchFieldsWithCalls starts a group watch and preserves any native failure.
func watchFieldsWithCalls(api fieldWatchCalls, fieldsGroup FieldHandle, group GroupHandle, updateFreq int64, maxKeepAge float64, maxKeepSamples int32) error {
	result := api.watchFieldsResult(fieldsGroup, group, updateFreq, maxKeepAge, maxKeepSamples)
	if result == DCGM_ST_OK {
		return nil
	}
	return watchResult("error watching fields", result, api.nativeErrorText(result))
}

// watchFieldsResult starts a native group watch and returns its status.
func (cgoAdapter) watchFieldsResult(fieldsGroup FieldHandle, group GroupHandle, updateFreq int64, maxKeepAge float64, maxKeepSamples int32) int {
	return int(C.dcgmWatchFields(handle.handle, group.handle, fieldsGroup.handle,
		C.longlong(updateFreq), C.double(maxKeepAge), C.int(maxKeepSamples)))
}

// nativeErrorText returns the native description for a status code.
func (cgoAdapter) nativeErrorText(result int) string { return dcgmErrorText(C.dcgmReturn_t(result)) }

// watchResult adds operation context while preserving the native status code.
func watchResult(context string, result int, message string) error {
	return fmt.Errorf("%s: %w", context, &Error{msg: message, Code: C.dcgmReturn_t(result)})
}

// WatchFieldsWithGroup starts monitoring fields using default parameters.
// fieldsGroup is the handle of the field group to watch.
// group is the group handle to associate with the watch.
// Returns an error if the watch operation fails.
func WatchFieldsWithGroup(fieldsGroup FieldHandle, group GroupHandle) error {
	return WatchFieldsWithGroupEx(fieldsGroup, group, defaultUpdateFreq, defaultMaxKeepAge, defaultMaxKeepSamples)
}

// UnwatchFields stops monitoring the specified fields for a GPU group.
// fieldsGroup is the handle to the field group to stop watching.
// group is the handle to the GPU group to stop watching.
func UnwatchFields(fieldsGroup FieldHandle, group GroupHandle) error {
	result := C.dcgmUnwatchFields(handle.handle, group.handle, fieldsGroup.handle)
	if err := errorString(result); err != nil {
		return fmt.Errorf("error unwatching fields: %w", err)
	}
	return nil
}

// WatchFieldValue starts monitoring one field on a GPU or, for a global field,
// on the system. DCGM resolves global fields to its system entity, so gpuID is
// ignored for fields whose metadata scope is global.
//
// updateFreq controls how often DCGM updates the field. DCGM retains samples
// for maxKeepAge or maxKeepSamples, whichever bound is reached first. At least
// one retention bound must be positive. maxKeepSamples must fit in DCGM's
// 32-bit C API count argument. Runtime errors wrap *Error. DCGM 4.8 rejects
// profiling and GPM intervals below 100 ms with DCGM_ST_WATCH_FREQUENCY.
func WatchFieldValue(
	gpuID uint, fieldID Short, updateFreq, maxKeepAge time.Duration, maxKeepSamples int,
) error {
	return watchFieldValueWithCalls(cgoAdapter{}, gpuID, fieldID, updateFreq, maxKeepAge, maxKeepSamples)
}

// watchFieldValueWithCalls validates a single-field watch before native dispatch.
func watchFieldValueWithCalls(api fieldWatchCalls, gpuID uint, fieldID Short, updateFreq, maxKeepAge time.Duration, maxKeepSamples int) error {
	if updateFreq < time.Microsecond || maxKeepAge < 0 || maxKeepSamples < 0 ||
		maxKeepSamples > maxWatchFieldValueSamples || (maxKeepAge == 0 && maxKeepSamples == 0) {
		return newBadParameterError()
	}

	result := api.watchFieldValueResult(gpuID, fieldID, updateFreq, maxKeepAge, maxKeepSamples)
	if result == DCGM_ST_OK {
		return nil
	}
	return watchResult("error watching field value", result, api.nativeErrorText(result))
}

// watchFieldValueResult converts watch settings to native units and returns the status.
func (cgoAdapter) watchFieldValueResult(gpuID uint, fieldID Short, updateFreq, maxKeepAge time.Duration, maxKeepSamples int) int {
	return int(C.dcgmWatchFieldValue(
		handle.handle,
		C.int(gpuID),
		C.ushort(fieldID),
		C.longlong(updateFreq.Microseconds()),
		C.double(maxKeepAge.Seconds()),
		C.int(maxKeepSamples),
	))
}

// UnwatchFieldValue stops monitoring a field previously started with
// WatchFieldValue. When clearCache is true, DCGM also removes the retained
// samples for the field. For a global field, gpuID is ignored.
func UnwatchFieldValue(gpuID uint, fieldID Short, clearCache bool) error {
	clearCacheValue := C.int(0)
	if clearCache {
		clearCacheValue = 1
	}

	result := C.dcgmUnwatchFieldValue(
		handle.handle,
		C.int(gpuID),
		C.ushort(fieldID),
		clearCacheValue,
	)
	if err := errorString(result); err != nil {
		return fmt.Errorf("error unwatching field value: %w", err)
	}

	return nil
}

// GetMultipleValuesForField returns up to maxSamples retained samples for a
// field in ascending timestamp order. A zero startTime or endTime leaves that
// bound open. maxSamples must be between 1 and 1024. For a global field,
// gpuID is ignored.
func GetMultipleValuesForField(
	gpuID uint, fieldID Short, maxSamples int, startTime, endTime time.Time,
) ([]FieldValue_v1, error) {
	if maxSamples <= 0 || maxSamples > maxFieldValueHistorySamples {
		return nil, newBadParameterError()
	}

	values := acquireFieldValueSlice(maxSamples)
	defer releaseFieldValueSlice(values)

	startTimeMicros := int64(0)
	if !startTime.IsZero() {
		startTimeMicros = startTime.UnixMicro()
	}
	endTimeMicros := int64(0)
	if !endTime.IsZero() {
		endTimeMicros = endTime.UnixMicro()
	}

	count := C.int(maxSamples)
	result := C.dcgmGetMultipleValuesForField(
		handle.handle,
		C.int(gpuID),
		C.ushort(fieldID),
		&count,
		C.longlong(startTimeMicros),
		C.longlong(endTimeMicros),
		C.DCGM_ORDER_ASCENDING,
		&values.values[0],
	)
	if err := errorString(result); err != nil {
		return nil, fmt.Errorf("error getting multiple field values: %w", err)
	}

	if err := checkFieldValueCount(int(count), maxSamples); err != nil {
		return nil, err
	}

	return toFieldValue(values.values[:count]), nil
}

// checkFieldValueCount checks that the sample count DCGM reported fits the
// buffer that was passed in. A count below zero or above maxSamples would
// otherwise make the slice of that buffer panic.
func checkFieldValueCount(count, maxSamples int) error {
	if count < 0 || count > maxSamples {
		return fmt.Errorf("DCGM returned %d field values, expected between 0 and %d", count, maxSamples)
	}
	return nil
}

var (
	fieldValuePool   sync.Pool
	fieldValueV2Pool sync.Pool
)

func reusableSliceCapacity(size, capacity int) bool {
	return size <= poolCapacityThreshold && capacity <= poolCapacityThreshold &&
		capacity >= size && capacity <= size*4
}

type pooledSlice[T any] struct {
	values []T
	holder *[]T
}

func acquirePooledSlice[T any](pool *sync.Pool, size int) pooledSlice[T] {
	if size > poolCapacityThreshold {
		return pooledSlice[T]{values: make([]T, size)}
	}
	if value := pool.Get(); value != nil {
		if holder, ok := value.(*[]T); ok && reusableSliceCapacity(size, cap(*holder)) {
			return pooledSlice[T]{values: (*holder)[:size], holder: holder}
		}
		// Keep rejected entries available for a later compatible request.
		pool.Put(value)
	}
	values := make([]T, size)
	return pooledSlice[T]{values: values, holder: &values}
}

func releasePooledSlice[T any](pool *sync.Pool, pooled pooledSlice[T]) {
	if pooled.holder == nil {
		return
	}
	clear(pooled.values)
	*pooled.holder = pooled.values[:0]
	pool.Put(pooled.holder)
}

func acquireFieldValueSlice(size int) pooledSlice[C.dcgmFieldValue_v1] {
	return acquirePooledSlice[C.dcgmFieldValue_v1](&fieldValuePool, size)
}

func releaseFieldValueSlice(pooled pooledSlice[C.dcgmFieldValue_v1]) {
	releasePooledSlice(&fieldValuePool, pooled)
}

func acquireFieldValueV2Slice(size int) pooledSlice[C.dcgmFieldValue_v2] {
	return acquirePooledSlice[C.dcgmFieldValue_v2](&fieldValueV2Pool, size)
}

func releaseFieldValueV2Slice(pooled pooledSlice[C.dcgmFieldValue_v2]) {
	releasePooledSlice(&fieldValueV2Pool, pooled)
}

func fieldIDPointer(fields []Short) *C.ushort {
	return (*C.ushort)(unsafe.Pointer(&fields[0]))
}

func newBadParameterError() *Error {
	return &Error{
		msg:  "Bad parameter passed to function",
		Code: C.DCGM_ST_BADPARAM,
	}
}

// GetLatestValuesForFields retrieves the most recent values for the specified fields.
// gpu is the ID of the GPU to query.
// fields is a slice of field IDs to retrieve.
// An empty fields slice is rejected before querying DCGM.
// Returns a slice of field values and any error encountered.
func GetLatestValuesForFields(gpu uint, fields []Short) ([]FieldValue_v1, error) {
	return cgoAdapter{}.getLatestValuesForFields(gpu, fields)
}

// getLatestValuesForFields reads and converts the latest native field values for one GPU.
func (cgoAdapter) getLatestValuesForFields(gpu uint, fields []Short) ([]FieldValue_v1, error) {
	if len(fields) == 0 {
		return nil, newBadParameterError()
	}

	values := acquireFieldValueSlice(len(fields))
	defer releaseFieldValueSlice(values)

	result := C.dcgmGetLatestValuesForFields(
		handle.handle, C.int(gpu), fieldIDPointer(fields), C.uint(len(fields)), &values.values[0],
	)
	runtime.KeepAlive(fields)
	if err := errorString(result); err != nil {
		return nil, fmt.Errorf("error reading latest field values: %w", err)
	}

	// Convert to our return type before returning
	return toFieldValue(values.values), nil
}

// LinkGetLatestValues retrieves the latest values for specified fields of a link entity.
// index is the physical link index (at most 65535).
// parentId is the native GPU or switch ID (at most 255); zero is valid.
// fields is a slice of field IDs to retrieve.
// Returns a slice of field values and any error encountered.
func LinkGetLatestValues(index uint, parentType Field_Entity_Group, parentId uint, fields []Short) ([]FieldValue_v1, error) {
	return linkGetLatestValues(index, parentType, parentId, fields, EntityGetLatestValues)
}

// linkGetLatestValues shares checked native identity conversion with group admission.
func linkGetLatestValues(index uint, parentType Field_Entity_Group, parentID uint, fields []Short,
	read func(Field_Entity_Group, uint, []Short) ([]FieldValue_v1, error),
) ([]FieldValue_v1, error) {
	entity, err := LinkEntityPair(index, parentType, parentID)
	if err != nil {
		return nil, err
	}

	return read(entity.EntityGroupId, entity.EntityId, fields)
}

// EntityGetLatestValues retrieves the latest values for specified fields of any entity.
// entityGroup specifies the type of entity to query.
// entityId is the ID of the entity.
// fields is a slice of field IDs to retrieve.
// An empty fields slice is rejected before querying DCGM.
// Returns a slice of field values and any error encountered.
func EntityGetLatestValues(entityGroup Field_Entity_Group, entityId uint, fields []Short) ([]FieldValue_v1, error) {
	if len(fields) == 0 {
		return nil, newBadParameterError()
	}

	values := acquireFieldValueSlice(len(fields))
	defer releaseFieldValueSlice(values)

	result := C.dcgmEntityGetLatestValues(handle.handle, C.dcgm_field_entity_group_t(entityGroup), C.int(entityId),
		fieldIDPointer(fields), C.uint(len(fields)), &values.values[0])
	runtime.KeepAlive(fields)
	if result != C.DCGM_ST_OK {
		return nil, &Error{msg: dcgmErrorText(result), Code: result}
	}

	return toFieldValue(values.values), nil
}

// EntitiesGetLatestValues retrieves the latest values for specified fields across multiple entities.
// entities is a slice of entity pairs to query.
// fields is a slice of field IDs to retrieve.
// flags specify additional options for the query.
// An empty entities or fields slice is rejected before querying DCGM.
// Returns a slice of field values and any error encountered.
func EntitiesGetLatestValues(entities []GroupEntityPair, fields []Short, flags uint) ([]FieldValue_v2, error) {
	return cgoAdapter{}.entitiesGetLatestValues(entities, fields, flags)
}

// entitiesGetLatestValues reads and converts native field values for the requested entities.
func (cgoAdapter) entitiesGetLatestValues(entities []GroupEntityPair, fields []Short, flags uint) ([]FieldValue_v2, error) {
	if len(fields) == 0 || len(entities) == 0 {
		return nil, newBadParameterError()
	}

	values := acquireFieldValueV2Slice(len(fields) * len(entities))
	defer releaseFieldValueV2Slice(values)

	cEntities := make([]C.dcgmGroupEntityPair_t, len(entities))
	cPtrEntities := *(*[]C.dcgmGroupEntityPair_t)(unsafe.Pointer(&cEntities))
	for i, entity := range entities {
		cEntities[i] = C.dcgmGroupEntityPair_t{
			C.dcgm_field_entity_group_t(entity.EntityGroupId),
			C.dcgm_field_eid_t(entity.EntityId),
		}
	}

	result := C.dcgmEntitiesGetLatestValues(handle.handle, &cPtrEntities[0], C.uint(len(entities)),
		fieldIDPointer(fields), C.uint(len(fields)), C.uint(flags), &values.values[0])
	runtime.KeepAlive(fields)
	if err := errorString(result); err != nil {
		return nil, err
	}

	return toFieldValue_v2(values.values), nil
}

// UpdateAllFields forces an update of all field values.
// Returns an error if the update fails.
func UpdateAllFields() error {
	return cgoAdapter{}.updateAllFields()
}

// updateAllFields asks DCGM to refresh all watched fields and waits for completion.
func (cgoAdapter) updateAllFields() error {
	waitForUpdate := C.int(1)
	result := C.dcgmUpdateAllFields(handle.handle, waitForUpdate)

	if err := errorString(result); err != nil {
		return err
	}

	return nil
}

func toFieldValue(cfields []C.dcgmFieldValue_v1) []FieldValue_v1 {
	fields := make([]FieldValue_v1, len(cfields))
	for i := range cfields {
		fields[i] = FieldValue_v1{
			Version:   uint(cfields[i].version),
			FieldID:   Short(cfields[i].fieldId),
			FieldType: uint(cfields[i].fieldType),
			Status:    int(cfields[i].status),
			TS:        int64(cfields[i].ts),
			Value:     cfields[i].value,
		}
	}

	return fields
}

// Int64 returns the field value as an int64.
func (fv FieldValue_v1) Int64() int64 {
	return *(*int64)(unsafe.Pointer(&fv.Value[0]))
}

// Float64 returns the field value as a float64.
func (fv FieldValue_v1) Float64() float64 {
	return *(*float64)(unsafe.Pointer(&fv.Value[0]))
}

// String returns the field value as a string.
func (fv FieldValue_v1) String() string {
	text, _ := fieldStringBytes(fv.Value[:])
	return string(text)
}

// Blob returns the raw field value as a byte array.
func (fv FieldValue_v1) Blob() [4096]byte {
	return fv.Value
}

func toFieldValue_v2(cfields []C.dcgmFieldValue_v2) []FieldValue_v2 {
	fields := make([]FieldValue_v2, len(cfields))
	for i := range cfields {
		value := &cfields[i]
		fields[i] = FieldValue_v2{
			Version:       uint(value.version),
			EntityGroupId: Field_Entity_Group(value.entityGroupId),
			EntityID:      uint(value.entityId),
			FieldID:       Short(value.fieldId),
			FieldType:     uint(value.fieldType),
			Status:        int(value.status),
			TS:            int64(value.ts),
			Value:         value.value,
		}
		if fields[i].FieldType == DCGM_FT_STRING {
			fields[i].StringValue = fieldStringPointer(value.value[:])
		}
	}
	return fields
}

// The string member is shorter than the binary union member.
const fieldStringCapacity = C.DCGM_MAX_STR_LENGTH

func fieldStringBytes(value []byte) ([]byte, bool) {
	text, _, terminated := bytes.Cut(value[:fieldStringCapacity], []byte{0})
	return text, terminated
}

func fieldStringPointer(value []byte) *string {
	text, _ := fieldStringBytes(value)
	str := string(text)
	return &str
}

func dcgmFieldValue_v1ToFieldValue_v2(
	fieldEntityGroup Field_Entity_Group, entityId uint, cfields []C.dcgmFieldValue_v1,
) []FieldValue_v2 {
	fields := make([]FieldValue_v2, len(cfields))
	for i := range cfields {
		fields[i] = FieldValue_v2{
			Version:       C.dcgmFieldValue_version2,
			EntityGroupId: fieldEntityGroup,
			EntityID:      entityId,
			FieldID:       Short(cfields[i].fieldId),
			FieldType:     uint(cfields[i].fieldType),
			Status:        int(cfields[i].status),
			TS:            int64(cfields[i].ts),
			Value:         cfields[i].value,
			StringValue:   nil,
		}

		if uint(cfields[i].fieldType) == DCGM_FT_STRING {
			fields[i].StringValue = fieldStringPointer(cfields[i].value[:])
		}
	}

	return fields
}

// Int64 returns the field value as an int64.
func (fv FieldValue_v2) Int64() int64 {
	return *(*int64)(unsafe.Pointer(&fv.Value[0]))
}

// Float64 returns the field value as a float64.
func (fv FieldValue_v2) Float64() float64 {
	return *(*float64)(unsafe.Pointer(&fv.Value[0]))
}

// String returns the field value as a string.
func (fv FieldValue_v2) String() string {
	text, _ := fieldStringBytes(fv.Value[:])
	return string(text)
}

// Blob returns the raw field value as a byte array.
func (fv FieldValue_v2) Blob() [4096]byte {
	return fv.Value
}

// FindFirstNonAsciiIndex returns the index of the first non-ASCII character in the byte array.
// Returns 4096 if no non-ASCII character is found.
func FindFirstNonAsciiIndex(value [4096]byte) int {
	for i := 0; i < 4096; i++ {
		if value[i] > unicode.MaxASCII || value[i] < 33 {
			return i
		}
	}

	return 4096
}

// Fv2_String returns the string value of a FieldValue_v2.
func Fv2_String(fv FieldValue_v2) string {
	if fv.FieldType == DCGM_FT_STRING {
		return *fv.StringValue
	} else {
		return string(fv.Value[:])
	}
}

// Fv2_Blob returns the raw field value of a FieldValue_v2 as a byte array.
func Fv2_Blob(fv FieldValue_v2) [4096]byte {
	return fv.Value
}

// ToFieldMeta converts a C DCGM field metadata structure to a Go FieldMeta struct.
// In case of an invalid fieldInfo pointer, it returns a zeroed FieldMeta.
func ToFieldMeta(fieldInfo C.dcgm_field_meta_p) FieldMeta {
	if fieldInfo == nil {
		return FieldMeta{}
	}
	return FieldMeta{
		FieldID:     Short(fieldInfo.fieldId),
		FieldType:   byte(fieldInfo.fieldType),
		Size:        byte(fieldInfo.size),
		Tag:         C.GoString((*C.char)(unsafe.Pointer(&fieldInfo.tag[0]))),
		Scope:       int(fieldInfo.scope),
		NvmlFieldID: int(fieldInfo.nvmlFieldId),
		EntityLevel: Field_Entity_Group(fieldInfo.entityLevel),
	}
}

// FieldGetByID retrieves field metadata for the specified field ID.
// If a field is missing from an initialized catalog, the error matches errors.ErrUnsupported.
func FieldGetByID(fieldID Short) (FieldMeta, error) {
	mux.Lock()
	defer mux.Unlock()

	return fieldMetadataByID(fieldID, func(id Short) C.dcgm_field_meta_p {
		return C.DcgmFieldGetById(C.ushort(id))
	})
}

// fieldMetadataByID reports a missing field as unsupported when the catalog is available.
func fieldMetadataByID(fieldID Short, lookup func(Short) C.dcgm_field_meta_p) (FieldMeta, error) {
	fieldInfo := lookup(fieldID)
	if fieldInfo != nil && fieldInfo.fieldType != 0 {
		return ToFieldMeta(fieldInfo), nil
	}

	message := fmt.Sprintf("field ID %d not recognized by DCGM", fieldID)
	if fieldInfo != nil {
		message = fmt.Sprintf("field ID %d is not supported by DCGM", fieldID)
	}
	// A session can remain open after FieldsTerm clears the field catalog.
	known := lookup(DCGM_FI_DEV_GPU_TEMP)
	if known != nil && known.fieldType != 0 {
		return FieldMeta{}, fmt.Errorf("%s: %w", message, errors.ErrUnsupported)
	}
	return FieldMeta{}, errors.New(message)
}

// GetAllSupportedFieldsMetadata retrieves metadata for all supported DCGM fields.
// It returns a map of field IDs to their corresponding FieldMeta information.
// Unsupported fields are excluded from the resulting map.
func GetAllSupportedFieldsMetadata() map[Short]FieldMeta {
	fields := make(map[Short]FieldMeta)
	for _, id := range dcgmFields {
		if fieldInfo, err := FieldGetByID(id); err == nil {
			fields[id] = fieldInfo
		}
	}
	return fields
}

// FieldsInit initializes the DCGM fields module.
// Returns an integer status code.
func FieldsInit() int {
	mux.Lock()
	defer mux.Unlock()
	return int(C.DcgmFieldsInit())
}

// FieldsTerm terminates the DCGM fields module.
// Returns an integer status code.
func FieldsTerm() int {
	mux.Lock()
	defer mux.Unlock()
	return int(C.DcgmFieldsTerm())
}

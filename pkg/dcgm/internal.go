/*
 * Copyright (c) 2023, NVIDIA CORPORATION.  All rights reserved.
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

// Package dcgm provides bindings for NVIDIA's Data Center GPU Manager (DCGM)
package dcgm

/*
#cgo linux LDFLAGS: -ldl -Wl,--export-dynamic -Wl,--unresolved-symbols=ignore-in-object-files
#cgo darwin LDFLAGS: -ldl -Wl,--export-dynamic -Wl,-undefined,dynamic_lookup

#include <stdint.h>
#include <stdbool.h>
#include <dlfcn.h>
#include "dcgm_test_apis.h"
#include "dcgm_test_structs.h"
#include "dcgm_structs_internal.h"

DCGM_CASSERT(sizeof(dcgmEntitiesGetLatestValues_v4) <= ((4 * 1024 * 1024) - 24),
             dcgmEntitiesGetLatestValues_v4_exceeds_proto_limit);

// dcgm_test_apis.h declares this function as dcgmEntityInjectFieldValue, but
// libdcgm exports it as dcgmInjectEntityFieldValue. Look up the exported name
// in the loaded library with dlsym.
static dcgmReturn_t loadedInjectEntityFieldValue(void *library,
                                            dcgmHandle_t handle,
                                            dcgm_field_entity_group_t entityGroup,
                                            dcgm_field_eid_t entityId,
                                            dcgmInjectFieldValue_t *value)
{
    if (library == NULL)
    {
        return DCGM_ST_FUNCTION_NOT_FOUND;
    }
    typedef dcgmReturn_t (*entityInjectionFunction)(dcgmHandle_t,
                                                  dcgm_field_entity_group_t,
                                                  dcgm_field_eid_t,
                                                  dcgmInjectFieldValue_t *);

    entityInjectionFunction injectValue =
        (entityInjectionFunction)dlsym(library, "dcgmInjectEntityFieldValue");
    if (injectValue == NULL)
    {
        return DCGM_ST_FUNCTION_NOT_FOUND;
    }
    return injectValue(handle, entityGroup, entityId, value);
}
*/
import "C"

import (
	"fmt"
	"math"
	"unsafe"
)

const maxFakeEntities = C.DCGM_MAX_HIERARCHY_INFO

// Native symbols and feature names for the test APIs in this file.
const (
	createFakeEntitiesSymbol        = "dcgmCreateFakeEntities"
	createFakeEntitiesFeature       = "DCGM fake entity creation"
	injectEntityFieldValueSymbol    = "dcgmInjectEntityFieldValue"
	injectEntityFieldValueFeature   = "DCGM entity field-value injection"
	setEntityNvLinkLinkStateSymbol  = "dcgmSetEntityNvLinkLinkState"
	setEntityNvLinkLinkStateFeature = "DCGM NvLink link-state injection"
)

// MigHierarchyInfo represents the Multi-Instance GPU (MIG) hierarchy information
// for a GPU entity and its relationship to other entities
type MigHierarchyInfo struct {
	// Entity represents the current GPU entity in the hierarchy
	Entity GroupEntityPair
	// Parent represents the parent GPU entity in the hierarchy
	Parent GroupEntityPair
	// SliceProfile defines the MIG profile configuration for this entity
	SliceProfile MigProfile
}

// CreateFakeEntities creates test entities with the specified MIG hierarchy information.
// This function is intended for testing purposes only. DCGM rejects it unless
// DCGM_ENABLE_INJECTION_APIS=1 is set in the host engine's environment; DCGM
// reads the setting on every call.
//
// It returns the entity IDs DCGM assigned, in request order. An empty list
// returns no IDs and makes no native call. A list longer than DCGM accepts,
// or an entity or parent group or ID that does not fit in 32 bits, returns an
// error without a native call. When no library is loaded or it lacks
// dcgmCreateFakeEntities, the error is a *FeatureUnavailableError. When DCGM
// rejects the request, the error wraps *Error with the DCGM status.
func CreateFakeEntities(entities []MigHierarchyInfo) ([]uint, error) {
	if len(entities) == 0 {
		return []uint{}, nil
	}

	if len(entities) > maxFakeEntities {
		return nil, fmt.Errorf("create fake entities: got %d entities; DCGM accepts at most %d", len(entities), maxFakeEntities)
	}

	for i := range entities {
		if !fitsNativeEntity(entities[i].Entity) || !fitsNativeEntity(entities[i].Parent) {
			return nil, fmt.Errorf("create fake entities: entity %d or its parent has a group or ID that exceeds uint32", i)
		}
	}

	if !dcgmSymbolAvailable(createFakeEntitiesSymbol) {
		return nil, &FeatureUnavailableError{Feature: createFakeEntitiesFeature, Symbol: createFakeEntitiesSymbol}
	}

	ccfe := C.dcgmCreateFakeEntities_v2{
		version:     C.dcgmCreateFakeEntities_version2,
		numToCreate: C.uint(len(entities)),
		entityList:  [C.DCGM_MAX_HIERARCHY_INFO]C.dcgmMigHierarchyInfo_t{},
	}

	for i := range entities {
		entity := entities[i]
		ccfe.entityList[i] = C.dcgmMigHierarchyInfo_t{
			entity: C.dcgmGroupEntityPair_t{
				entityGroupId: C.dcgm_field_entity_group_t(entity.Entity.EntityGroupId),
				entityId:      C.uint(entity.Entity.EntityId),
			},
			parent: C.dcgmGroupEntityPair_t{
				entityGroupId: C.dcgm_field_entity_group_t(entity.Parent.EntityGroupId),
				entityId:      C.uint(entity.Parent.EntityId),
			},
			sliceProfile: C.dcgmMigProfile_t(entity.SliceProfile),
		}
	}
	result := C.dcgmCreateFakeEntities(handle.handle, &ccfe)
	if err := dcgmFeatureResult(createFakeEntitiesFeature, createFakeEntitiesSymbol, result, dcgmErrorText(result)); err != nil {
		return nil, fmt.Errorf("create fake entities: %w", err)
	}

	// Check the returned count against the request before reading any IDs.
	if int(ccfe.numToCreate) != len(entities) {
		return nil, fmt.Errorf("create fake entities: DCGM reported %d entities for %d requested", ccfe.numToCreate, len(entities))
	}

	entityIDs := make([]uint, len(entities))
	for i := range entityIDs {
		entityIDs[i] = uint(ccfe.entityList[i].entity.entityId)
	}

	return entityIDs, nil
}

// InjectFieldValue injects a test value for one field of a GPU into DCGM's
// field cache. It is the GPU form of InjectEntityFieldValue and follows the
// same value, timestamp and error rules.
//
// This function is intended for testing purposes only. DCGM rejects it unless
// DCGM_ENABLE_INJECTION_APIS=1 is set in the host engine's environment; DCGM
// reads the setting on every call.
//
// Parameters:
//   - gpu: The GPU ID to inject the field value for
//   - fieldID: The DCGM field identifier
//   - fieldType: The type of the field (DCGM_FT_INT64, DCGM_FT_DOUBLE or DCGM_FT_STRING)
//   - status: Ignored. DCGM does not store a status for injected values.
//   - ts: The timestamp in microseconds since the Unix epoch; 0 lets DCGM use the current time
//   - value: The value to inject (must match fieldType)
//
// Returns an error if the injection fails
func InjectFieldValue(gpu uint, fieldID Short, fieldType uint, status int, ts int64, value any) error {
	return InjectEntityFieldValue(GroupEntityPair{EntityGroupId: FE_GPU, EntityId: gpu}, fieldID, fieldType, ts, value)
}

// InjectEntityFieldValue injects a test value for one field of any entity
// into DCGM's field cache, as if DCGM had sampled it at ts.
//
// This function is intended for testing purposes only. DCGM rejects it with
// DCGM_ST_NOT_SUPPORTED unless DCGM_ENABLE_INJECTION_APIS=1 is set in the
// host engine's environment; DCGM reads the setting on every call.
//
// value must be an int64 for DCGM_FT_INT64, a float64 for DCGM_FT_DOUBLE, or
// a string for DCGM_FT_STRING. Any other pairing, a string longer than DCGM's
// string limit, a string with a NUL byte, or an entity group or ID that does
// not fit in 32 bits returns an error before any native call; strings are
// never cut short. ts is in microseconds since the Unix epoch, and 0 lets DCGM
// use the current time.
//
// When no library is loaded or it lacks dcgmInjectEntityFieldValue, the
// error is a *FeatureUnavailableError. When DCGM rejects the value, the error
// wraps *Error with the DCGM status.
func InjectEntityFieldValue(entity GroupEntityPair, fieldID Short, fieldType uint, ts int64, value any) error {
	if entity.EntityGroupId > math.MaxUint32 {
		return fmt.Errorf("inject field %d for entity group %d: entity group exceeds uint32", fieldID, entity.EntityGroupId)
	}

	if entity.EntityId > math.MaxUint32 {
		return fmt.Errorf("inject field %d for %s %d: entity ID exceeds uint32", fieldID, entity.EntityGroupId, entity.EntityId)
	}

	native, err := newInjectFieldValueRequest(fieldID, fieldType, ts, value)
	if err != nil {
		return fmt.Errorf("inject field %d for %s %d: %w", fieldID, entity.EntityGroupId, entity.EntityId, err)
	}

	if !dcgmSymbolAvailable(injectEntityFieldValueSymbol) {
		return &FeatureUnavailableError{Feature: injectEntityFieldValueFeature, Symbol: injectEntityFieldValueSymbol}
	}

	result := C.loadedInjectEntityFieldValue(
		dcgmLibHandle,
		handle.handle,
		C.dcgm_field_entity_group_t(entity.EntityGroupId),
		C.dcgm_field_eid_t(entity.EntityId),
		&native,
	)
	if err := dcgmFeatureResult(injectEntityFieldValueFeature, injectEntityFieldValueSymbol, result, dcgmErrorText(result)); err != nil {
		return fmt.Errorf("inject field %d for %s %d: %w", fieldID, entity.EntityGroupId, entity.EntityId, err)
	}

	return nil
}

// newInjectFieldValueRequest builds the native injection request. It checks that the
// Go value matches the field type and writes it to the matching union member.
func newInjectFieldValueRequest(fieldID Short, fieldType uint, ts int64, value any) (C.dcgmInjectFieldValue_t, error) {
	native := C.dcgmInjectFieldValue_t{
		version:   C.dcgmInjectFieldValue_version1,
		fieldId:   C.ushort(fieldID),
		fieldType: C.ushort(fieldType),
		ts:        C.int64_t(ts),
	}

	switch fieldType {
	case DCGM_FT_INT64:
		i64Val, ok := value.(int64)
		if !ok {
			return native, fmt.Errorf("field type DCGM_FT_INT64 requires int64, got %T", value)
		}
		*(*C.int64_t)(unsafe.Pointer(&native.value[0])) = C.int64_t(i64Val)
	case DCGM_FT_DOUBLE:
		dblVal, ok := value.(float64)
		if !ok {
			return native, fmt.Errorf("field type DCGM_FT_DOUBLE requires float64, got %T", value)
		}
		*(*C.double)(unsafe.Pointer(&native.value[0])) = C.double(dblVal)
	case DCGM_FT_STRING:
		strVal, ok := value.(string)
		if !ok {
			return native, fmt.Errorf("field type DCGM_FT_STRING requires string, got %T", value)
		}
		if err := copyInjectedString(&native, strVal); err != nil {
			return native, err
		}
	default:
		return native, fmt.Errorf("unsupported field type %d; use DCGM_FT_INT64, DCGM_FT_DOUBLE or DCGM_FT_STRING", fieldType)
	}

	return native, nil
}

// copyInjectedString writes value as a NUL-terminated string into the
// request's value union. It returns an error instead of cutting value short.
func copyInjectedString(native *C.dcgmInjectFieldValue_t, value string) error {
	if err := checkCStringFits("string value", value, C.DCGM_MAX_STR_LENGTH); err != nil {
		return err
	}

	// The request starts zeroed, so the byte after the copy ends the string.
	copy(native.value[:], value)

	return nil
}

// SetEntityNvLinkLinkState sets the state DCGM reports for one NvLink link of
// a GPU or NVSwitch, such as a fake switch made by CreateFakeEntities.
// GetNvLinkLinkStatus reads the state back.
//
// This function is intended for testing purposes only. DCGM rejects it with
// DCGM_ST_NOT_SUPPORTED unless DCGM_ENABLE_INJECTION_APIS=1 is set in the
// host engine's environment; DCGM reads the setting on every call.
//
// entity must be an FE_GPU or FE_SWITCH entity with an ID that fits in 32
// bits, linkID below the group's link count (36 for a GPU, 256 for an
// NVSwitch), and state one of the Link_State constants; otherwise it returns
// an error without a native call. DCGM 4.8 does not report an unknown GPU or
// switch ID, so a nil error does not prove the link exists; confirm the state
// with GetNvLinkLinkStatus.
// When no library is loaded or it lacks dcgmSetEntityNvLinkLinkState, the
// error is a *FeatureUnavailableError. When DCGM rejects the request, the
// error wraps *Error with the DCGM status.
func SetEntityNvLinkLinkState(entity GroupEntityPair, linkID uint, state Link_State) error {
	if entity.EntityGroupId != FE_GPU && entity.EntityGroupId != FE_SWITCH {
		return fmt.Errorf("set NvLink link state: entity group %s is not a GPU or NVSwitch", entity.EntityGroupId)
	}

	if entity.EntityId > math.MaxUint32 {
		return fmt.Errorf("set NvLink link state: %s ID %d exceeds uint32", entity.EntityGroupId, entity.EntityId)
	}

	if state > LS_UP {
		return fmt.Errorf("set NvLink link state: unknown link state %d", state)
	}

	if maxLinks := maxNvLinkLinks(entity.EntityGroupId); linkID >= maxLinks {
		return fmt.Errorf("set NvLink link state: link ID %d is out of range; a %s has links 0 to %d", linkID, entity.EntityGroupId, maxLinks-1)
	}

	if !dcgmSymbolAvailable(setEntityNvLinkLinkStateSymbol) {
		return &FeatureUnavailableError{Feature: setEntityNvLinkLinkStateFeature, Symbol: setEntityNvLinkLinkStateSymbol}
	}

	request := C.dcgmSetNvLinkLinkState_v1{
		version:       C.dcgmSetNvLinkLinkState_version1,
		entityGroupId: C.dcgm_field_entity_group_t(entity.EntityGroupId),
		entityId:      C.dcgm_field_eid_t(entity.EntityId),
		linkId:        C.uint(linkID),
		linkState:     C.dcgmNvLinkLinkState_t(state),
	}
	result := C.dcgmSetEntityNvLinkLinkState(handle.handle, &request)
	if err := dcgmFeatureResult(setEntityNvLinkLinkStateFeature, setEntityNvLinkLinkStateSymbol, result, dcgmErrorText(result)); err != nil {
		return fmt.Errorf("set NvLink link %d state for %s %d: %w", linkID, entity.EntityGroupId, entity.EntityId, err)
	}

	return nil
}

// maxNvLinkLinks returns the number of NvLink links DCGM tracks for one GPU or
// NVSwitch. Callers check the group first; other groups return 0.
func maxNvLinkLinks(group Field_Entity_Group) uint {
	switch group {
	case FE_GPU:
		return C.DCGM_NVLINK_MAX_LINKS_PER_GPU
	case FE_SWITCH:
		return C.DCGM_NVLINK_MAX_LINKS_PER_NVSWITCH
	default:
		return 0
	}
}

// fitsNativeEntity reports whether an entity's group and ID both fit DCGM's
// 32-bit native fields, so converting them loses no bits.
func fitsNativeEntity(entity GroupEntityPair) bool {
	return entity.EntityGroupId <= math.MaxUint32 && entity.EntityId <= math.MaxUint32
}

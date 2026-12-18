package dcgm

import (
	"fmt"
	"math"
	"strings"
)

// ValueState says whether DCGM returned a real value, or a marker that
// explains why the value is unavailable. DCGM writes these markers into
// otherwise successful responses, for example NotSupported for the PCIe link
// of a vGPU. A marker is data about the GPU, not a failed call.
type ValueState uint8

const (
	// ValueBlank means DCGM has no value, for example because the field has
	// not been sampled yet. It is the zero value, so a Reading that was never
	// read is Blank.
	ValueBlank ValueState = iota
	// ValueOK means the value is real.
	ValueOK
	// ValueNotFound means DCGM does not know the field or entity.
	ValueNotFound
	// ValueNotSupported means the GPU or driver does not support the value.
	ValueNotSupported
	// ValueNotPermissioned means the caller is not allowed to read the value.
	ValueNotPermissioned
)

// String returns the state name, such as "NotSupported".
func (s ValueState) String() string {
	switch s {
	case ValueBlank:
		return "Blank"
	case ValueOK:
		return "OK"
	case ValueNotFound:
		return "NotFound"
	case ValueNotSupported:
		return "NotSupported"
	case ValueNotPermissioned:
		return "NotPermissioned"
	default:
		return fmt.Sprintf("ValueState(%d)", uint8(s))
	}
}

// MarshalText writes the state's name, so JSON shows "NotSupported" rather
// than a number.
func (s ValueState) MarshalText() ([]byte, error) {
	return []byte(s.String()), nil
}

// UnmarshalText reads a state name written by MarshalText. An unknown name is
// an error.
func (s *ValueState) UnmarshalText(text []byte) error {
	for _, state := range []ValueState{ValueBlank, ValueOK, ValueNotFound, ValueNotSupported, ValueNotPermissioned} {
		if state.String() == string(text) {
			*s = state
			return nil
		}
	}
	return fmt.Errorf("unknown value state %q", text)
}

// Reading is a value read from DCGM together with its state. Value holds the
// value only when State is ValueOK; otherwise it is the zero value of T, so a
// marker can never be mistaken for a measurement.
type Reading[T any] struct {
	Value T
	State ValueState
}

// OK reports whether the reading holds a real value.
func (r Reading[T]) OK() bool {
	return r.State == ValueOK
}

// readingOf pairs a value with its state, dropping the value when the state
// is not OK.
func readingOf[T any](value T, state ValueState) Reading[T] {
	if state != ValueOK {
		return Reading[T]{State: state}
	}

	return Reading[T]{Value: value, State: ValueOK}
}

// Int32State returns the state of a value from a 32-bit DCGM field or
// attribute, compared with DCGM's exact 32-bit markers. Pass the value
// unchanged; a 32-bit marker widened to 64 bits stays a 32-bit marker.
func Int32State(value int64) ValueState {
	switch value {
	case DCGM_FT_INT32_NOT_FOUND:
		return ValueNotFound
	case DCGM_FT_INT32_NOT_SUPPORTED:
		return ValueNotSupported
	case DCGM_FT_INT32_NOT_PERMISSIONED:
		return ValueNotPermissioned
	}

	if value >= DCGM_FT_INT32_BLANK {
		return ValueBlank
	}
	return ValueOK
}

// Int64State returns the state of a value from a 64-bit DCGM field,
// compared with DCGM's exact 64-bit markers.
func Int64State(value int64) ValueState {
	switch value {
	case DCGM_FT_INT64_NOT_FOUND:
		return ValueNotFound
	case DCGM_FT_INT64_NOT_SUPPORTED:
		return ValueNotSupported
	case DCGM_FT_INT64_NOT_PERMISSIONED:
		return ValueNotPermissioned
	}

	if value >= DCGM_FT_INT64_BLANK {
		return ValueBlank
	}
	return ValueOK
}

// Float64State returns the state of a value from a floating-point DCGM
// field, compared with DCGM's exact floating-point markers.
func Float64State(value float64) ValueState {
	switch value {
	case DCGM_FT_FP64_NOT_FOUND:
		return ValueNotFound
	case DCGM_FT_FP64_NOT_SUPPORTED:
		return ValueNotSupported
	case DCGM_FT_FP64_NOT_PERMISSIONED:
		return ValueNotPermissioned
	}

	if value >= DCGM_FT_FP64_BLANK {
		return ValueBlank
	}
	return ValueOK
}

// StringState returns the state of a DCGM string, such as a device
// identifier. DCGM's exact markers, for example "<<<NOT_SUPPORTED>>>", give
// their state; any other "<<<...>>>" text is Blank, as DCGM_STR_IS_BLANK
// defines it.
func StringState(value string) ValueState {
	text, _, _ := strings.Cut(value, "\x00")
	switch text {
	case DCGM_FT_STR_NOT_FOUND:
		return ValueNotFound
	case DCGM_FT_STR_NOT_SUPPORTED:
		return ValueNotSupported
	case DCGM_FT_STR_NOT_PERMISSIONED:
		return ValueNotPermissioned
	}

	if strings.HasPrefix(text, "<<<") && strings.Contains(text, ">>>") {
		return ValueBlank
	}
	return ValueOK
}

// fieldStatusState maps the status DCGM gives one field in a field read to
// a state. known is false for a status that means the read itself failed;
// the caller reports that as an error.
func fieldStatusState(status int) (state ValueState, known bool) {
	switch status {
	case DCGM_ST_OK:
		return ValueOK, true
	case DCGM_ST_NO_DATA, DCGM_ST_STALE_DATA, DCGM_ST_NOT_WATCHED:
		return ValueBlank, true
	case DCGM_ST_UNKNOWN_FIELD:
		return ValueNotFound, true
	case DCGM_ST_NOT_SUPPORTED, DCGM_ST_FIELD_UNSUPPORTED_BY_API:
		return ValueNotSupported, true
	case DCGM_ST_NO_PERMISSION, DCGM_ST_REQUIRES_ROOT:
		return ValueNotPermissioned, true
	default:
		return ValueBlank, false
	}
}

// int32Marker returns DCGM's 32-bit marker for a state that is not OK.
func int32Marker(state ValueState) int64 {
	switch state {
	case ValueNotFound:
		return DCGM_FT_INT32_NOT_FOUND
	case ValueNotSupported:
		return DCGM_FT_INT32_NOT_SUPPORTED
	case ValueNotPermissioned:
		return DCGM_FT_INT32_NOT_PERMISSIONED
	default:
		return DCGM_FT_INT32_BLANK
	}
}

// int64Marker returns DCGM's 64-bit marker for a state that is not OK.
func int64Marker(state ValueState) int64 {
	switch state {
	case ValueNotFound:
		return DCGM_FT_INT64_NOT_FOUND
	case ValueNotSupported:
		return DCGM_FT_INT64_NOT_SUPPORTED
	case ValueNotPermissioned:
		return DCGM_FT_INT64_NOT_PERMISSIONED
	default:
		return DCGM_FT_INT64_BLANK
	}
}

// float64Marker returns DCGM's floating-point marker for a state that is not OK.
func float64Marker(state ValueState) float64 {
	switch state {
	case ValueNotFound:
		return DCGM_FT_FP64_NOT_FOUND
	case ValueNotSupported:
		return DCGM_FT_FP64_NOT_SUPPORTED
	case ValueNotPermissioned:
		return DCGM_FT_FP64_NOT_PERMISSIONED
	default:
		return DCGM_FT_FP64_BLANK
	}
}

// uint32Reading reads a 32-bit unsigned DCGM attribute, such as a power
// limit or memory size, with its state.
func uint32Reading(value uint) Reading[uint] {
	// A value wider than 32 bits cannot be a 32-bit marker.
	if value > math.MaxUint32 {
		return readingOf(value, ValueOK)
	}
	return readingOf(value, Int32State(int64(value)))
}

// int64Reading reads a 64-bit DCGM field value with its state.
func int64Reading(value int64) Reading[int64] {
	return readingOf(value, Int64State(value))
}

// stringReading reads a DCGM string with its state.
func stringReading(value string) Reading[string] {
	return readingOf(value, StringState(value))
}

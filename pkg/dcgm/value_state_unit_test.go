package dcgm

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestValueStateConverters checks that each converter maps every DCGM marker
// of its type to the matching state, real values to OK, and other values in
// the marker range to Blank.
func TestValueStateConverters(t *testing.T) {
	t.Run("int32", func(t *testing.T) {
		for _, tt := range []struct {
			value int64
			want  ValueState
		}{
			{0, ValueOK},
			{DCGM_FT_INT32_BLANK - 1, ValueOK},
			{DCGM_FT_INT32_BLANK, ValueBlank},
			{DCGM_FT_INT32_NOT_FOUND, ValueNotFound},
			{DCGM_FT_INT32_NOT_SUPPORTED, ValueNotSupported},
			{DCGM_FT_INT32_NOT_PERMISSIONED, ValueNotPermissioned},
			{DCGM_FT_INT32_NOT_PERMISSIONED + 1, ValueBlank},
		} {
			require.Equal(t, tt.want, Int32State(tt.value), "value %#x", tt.value)
		}
	})

	t.Run("int64", func(t *testing.T) {
		for _, tt := range []struct {
			value int64
			want  ValueState
		}{
			{-1, ValueOK},
			{DCGM_FT_INT32_NOT_SUPPORTED, ValueOK},
			{DCGM_FT_INT64_BLANK - 1, ValueOK},
			{DCGM_FT_INT64_BLANK, ValueBlank},
			{DCGM_FT_INT64_NOT_FOUND, ValueNotFound},
			{DCGM_FT_INT64_NOT_SUPPORTED, ValueNotSupported},
			{DCGM_FT_INT64_NOT_PERMISSIONED, ValueNotPermissioned},
			{DCGM_FT_INT64_NOT_PERMISSIONED + 1, ValueBlank},
		} {
			require.Equal(t, tt.want, Int64State(tt.value), "value %#x", tt.value)
		}
	})

	t.Run("float64", func(t *testing.T) {
		for _, tt := range []struct {
			value float64
			want  ValueState
		}{
			{0.5, ValueOK},
			{DCGM_FT_FP64_BLANK, ValueBlank},
			{DCGM_FT_FP64_NOT_FOUND, ValueNotFound},
			{DCGM_FT_FP64_NOT_SUPPORTED, ValueNotSupported},
			{DCGM_FT_FP64_NOT_PERMISSIONED, ValueNotPermissioned},
			{DCGM_FT_FP64_NOT_PERMISSIONED + 1, ValueBlank},
		} {
			require.Equal(t, tt.want, Float64State(tt.value), "value %g", tt.value)
		}
	})

	t.Run("string", func(t *testing.T) {
		for _, tt := range []struct {
			value string
			want  ValueState
		}{
			{"", ValueOK},
			{"SN-0007", ValueOK},
			{"<<<", ValueOK},
			{DCGM_FT_STR_BLANK, ValueBlank},
			{DCGM_FT_STR_NOT_FOUND, ValueNotFound},
			{DCGM_FT_STR_NOT_SUPPORTED, ValueNotSupported},
			{DCGM_FT_STR_NOT_SUPPORTED + "\x00trailing bytes", ValueNotSupported},
			{DCGM_FT_STR_NOT_PERMISSIONED, ValueNotPermissioned},
			{"<<<UNAVAILABLE>>>", ValueBlank},
		} {
			require.Equal(t, tt.want, StringState(tt.value), "value %q", tt.value)
		}
	})
}

// TestFieldStatusState checks the state for each field status that marks a
// value unavailable, and that other statuses are reported as failed reads.
func TestFieldStatusState(t *testing.T) {
	for _, tt := range []struct {
		status    int
		want      ValueState
		wantKnown bool
	}{
		{DCGM_ST_OK, ValueOK, true},
		{DCGM_ST_NO_DATA, ValueBlank, true},
		{DCGM_ST_STALE_DATA, ValueBlank, true},
		{DCGM_ST_NOT_WATCHED, ValueBlank, true},
		{DCGM_ST_UNKNOWN_FIELD, ValueNotFound, true},
		{DCGM_ST_NOT_SUPPORTED, ValueNotSupported, true},
		{DCGM_ST_FIELD_UNSUPPORTED_BY_API, ValueNotSupported, true},
		{DCGM_ST_NO_PERMISSION, ValueNotPermissioned, true},
		{DCGM_ST_REQUIRES_ROOT, ValueNotPermissioned, true},
		{DCGM_ST_GENERIC_ERROR, ValueBlank, false},
		{DCGM_ST_CONNECTION_NOT_VALID, ValueBlank, false},
	} {
		state, known := fieldStatusState(tt.status)
		require.Equal(t, tt.want, state, "status %d", tt.status)
		require.Equal(t, tt.wantKnown, known, "status %d", tt.status)
	}
}

// TestMarkersRoundTrip checks that each marker helper writes a marker its
// converter reads back as the same state.
func TestMarkersRoundTrip(t *testing.T) {
	for _, state := range []ValueState{ValueBlank, ValueNotFound, ValueNotSupported, ValueNotPermissioned} {
		require.Equal(t, state, Int32State(int32Marker(state)), state.String())
		require.Equal(t, state, Int64State(int64Marker(state)), state.String())
		require.Equal(t, state, Float64State(float64Marker(state)), state.String())
	}
}

// TestReading checks that a Reading drops the value of an unavailable state
// and that the zero Reading is Blank.
func TestReading(t *testing.T) {
	require.Equal(t, Reading[uint]{Value: 72, State: ValueOK}, uint32Reading(72))
	require.Equal(t, Reading[uint]{State: ValueNotSupported}, uint32Reading(uint(DCGM_FT_INT32_NOT_SUPPORTED)))
	require.Equal(t, Reading[uint]{Value: math.MaxUint32 + 1, State: ValueOK}, uint32Reading(math.MaxUint32+1))
	require.Equal(t, Reading[int64]{State: ValueNotSupported}, int64Reading(DCGM_FT_INT64_NOT_SUPPORTED))
	require.Equal(t, Reading[string]{State: ValueNotSupported}, stringReading(DCGM_FT_STR_NOT_SUPPORTED))
	require.True(t, stringReading("GPU-0").OK())

	var zero Reading[int64]
	require.False(t, zero.OK())
	require.Equal(t, ValueBlank, zero.State)
}

// TestValueStateString checks the state names, including an unknown state.
func TestValueStateString(t *testing.T) {
	require.Equal(t, "OK", ValueOK.String())
	require.Equal(t, "Blank", ValueBlank.String())
	require.Equal(t, "NotFound", ValueNotFound.String())
	require.Equal(t, "NotSupported", ValueNotSupported.String())
	require.Equal(t, "NotPermissioned", ValueNotPermissioned.String())
	require.Equal(t, "ValueState(9)", ValueState(9).String())
}

// TestReadingJSON checks that a Reading writes its state by name and reads
// it back, and that an unknown state name is an error.
func TestReadingJSON(t *testing.T) {
	encoded, err := json.Marshal(Reading[int64]{State: ValueNotSupported})
	require.NoError(t, err)
	require.JSONEq(t, `{"Value":0,"State":"NotSupported"}`, string(encoded))

	var decoded Reading[int64]
	require.NoError(t, json.Unmarshal([]byte(`{"Value":5,"State":"OK"}`), &decoded))
	require.Equal(t, Reading[int64]{Value: 5, State: ValueOK}, decoded)

	require.ErrorContains(t, json.Unmarshal([]byte(`{"State":"Missing"}`), &decoded), `unknown value state "Missing"`)
}

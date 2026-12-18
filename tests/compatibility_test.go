package tests

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

// TestDCGMCompatibility qualifies one staged client and a separate hostengine.
func TestDCGMCompatibility(t *testing.T) {
	enabled, selected := os.LookupEnv("E2E_DCGM_COMPATIBILITY")
	if !selected {
		t.Skip("set E2E_DCGM_COMPATIBILITY=1 to qualify a staged DCGM pair")
	}
	require.Equal(t, "1", enabled, "E2E_DCGM_COMPATIBILITY must be 1")
	wantClient := os.Getenv("E2E_DCGM_EXPECT_CLIENT")
	wantPeer := os.Getenv("E2E_DCGM_EXPECT_PEER")
	require.NotEmpty(t, wantClient, "E2E_DCGM_EXPECT_CLIENT is required")
	require.NotEmpty(t, wantPeer, "E2E_DCGM_EXPECT_PEER is required")
	wantDigest, err := hex.DecodeString(os.Getenv("E2E_DCGM_CLIENT_SHA256"))
	require.NoError(t, err, "decode E2E_DCGM_CLIENT_SHA256")
	require.Len(t, wantDigest, sha256.Size, "E2E_DCGM_CLIENT_SHA256 must identify the staged library")

	address := os.Getenv("E2E_DCGM_HOSTENGINE_ADDRESS")
	require.True(t, strings.HasPrefix(address, "unix:///") && len(address) > len("unix:///"),
		"E2E_DCGM_HOSTENGINE_ADDRESS must name a private hostengine with an absolute unix:// socket")

	_, err = dcgm.Init(dcgm.Standalone, address)
	require.NoError(t, err, "connect to standalone hostengine %s", address)
	t.Cleanup(func() { require.NoError(t, dcgm.Shutdown()) })

	path, err := dcgm.GetLoadedLibraryPath()
	require.NoError(t, err)
	info, err := dcgm.GetVersionInfo()
	require.NoError(t, err)
	client, known := info.Release()
	require.True(t, known, "unreadable client build info %q", info.RawBuildInfoString)
	require.Equal(t, wantClient, client, "loaded DCGM client %s", path)
	peerInfo, err := dcgm.GetHostengineVersionInfo()
	require.NoError(t, err)
	peer, known := peerInfo.Release()
	require.True(t, known, "unreadable hostengine build info %q", peerInfo.RawBuildInfoString)
	require.Equal(t, wantPeer, peer, "connected DCGM hostengine at %s", address)

	// Resolve the file through the path reported by the loader, which can be a symlink.
	library, err := os.ReadFile(path)
	require.NoError(t, err, "read loaded library %s", path)
	digest := sha256.Sum256(library)
	require.Equal(t, wantDigest, digest[:], "loaded library %s", path)
	t.Logf("client=%s library=%s SHA256=%x peer=%s address=%s", client, path, digest, peer, address)

	gpus, err := dcgm.GetSupportedDevices()
	require.NoError(t, err)
	require.NotEmpty(t, gpus, "the selected hostengine must serve a supported GPU")
	gpu := gpus[0]
	device, err := dcgm.GetDeviceInfo(gpu)
	require.NoError(t, err)
	require.Equal(t, gpu, device.GPU)
	require.Equal(t, dcgm.ValueOK, device.UUIDReading.State, "GPU UUID")
	require.Regexp(t, gpuUUIDPattern, device.UUIDReading.Value)
	require.Equal(t, dcgm.ValueOK, device.PCI.FBTotalReading.State, "framebuffer capacity")
	require.Positive(t, device.PCI.FBTotalReading.Value, "framebuffer capacity in MiB")

	t.Run("watched_GPU_sample", func(t *testing.T) {
		checkCompatibilityWatch(t, gpu, device.UUIDReading.Value)
	})

	checkCompatibilityCalls(t, client, peer, gpus)
}

func checkCompatibilityCalls(t *testing.T, client, peer string, gpus []uint) {
	t.Helper()

	// These are directional protocol regressions. The release runner chooses
	// which pairs to exercise.
	if client == "4.7.1" && peer == "4.7.0" {
		t.Run("switch_enumeration_mismatch", func(t *testing.T) {
			switches, err := dcgm.GetEntityGroupEntities(dcgm.FE_SWITCH)
			requireCompatibilityMismatch(t, err)
			require.Empty(t, switches)
		})
	}

	switch [2]string{client, peer} {
	case [2]string{"4.7.1", "4.7.0"}, [2]string{"4.6.1", "4.7.1"}, [2]string{"4.7.0", "4.7.1"}, [2]string{"4.7.1", "4.6.1"}:
		t.Run("gpu_enumeration_mismatch", func(t *testing.T) {
			entities, err := dcgm.GetEntityGroupEntities(dcgm.FE_GPU)
			requireCompatibilityMismatch(t, err)
			require.Empty(t, entities)
		})
	default:
		t.Run("gpu_enumeration", func(t *testing.T) {
			entities, err := dcgm.GetEntityGroupEntities(dcgm.FE_GPU)
			require.NoError(t, err)
			count, err := dcgm.GetAllDeviceCount()
			require.NoError(t, err)
			require.Len(t, entities, int(count), "native enumeration must list every GPU")
			unique := make(map[uint]struct{}, len(entities))
			for _, id := range entities {
				unique[id] = struct{}{}
			}
			require.Len(t, unique, len(entities), "duplicate native GPU entity IDs in %v", entities)
			require.Subset(t, entities, gpus, "native enumeration must list every supported GPU")
			t.Logf("native enumeration returned %d GPU entities", len(entities))
		})
	}
	if (client == "4.7.1" && peer == "4.8.0") || (client == "4.8.0" && peer == "4.7.1") {
		t.Run("config_read_mismatch", func(t *testing.T) {
			group, err := dcgm.CreateGroup("binding-compatibility")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, dcgm.DestroyGroup(group)) })
			require.NoError(t, dcgm.AddToGroup(group, gpus[0]))
			configs, err := dcgm.ConfigGet(group, dcgm.ConfigCurrentState)
			requireCompatibilityMismatch(t, err)
			require.Empty(t, configs)
		})
	}
}

func checkCompatibilityWatch(t *testing.T, gpu uint, uuid string) {
	t.Helper()

	const field = dcgm.DCGM_FI_DEV_SM_CLOCK
	require.NoError(t, dcgm.WatchFieldValue(gpu, field, 100*time.Millisecond, 5*time.Second, 2))
	t.Cleanup(func() { require.NoError(t, dcgm.UnwatchFieldValue(gpu, field, false)) })

	var firstTimestamp, lastTimestamp int64
	var lastStatus int
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		values, err := dcgm.GetLatestValuesForFields(gpu, []dcgm.Short{field})
		require.NoError(t, err)
		require.Len(t, values, 1)
		sample := &values[0]
		lastTimestamp, lastStatus = sample.TS, sample.Status
		if lastStatus != dcgm.DCGM_ST_OK || lastTimestamp <= 0 {
			continue
		}
		require.Equal(t, field, sample.FieldID)
		require.Equal(t, dcgm.DCGM_FT_INT64, sample.FieldType)
		value := sample.Int64()
		require.Equal(t, dcgm.ValueOK, dcgm.Int64State(value), "blank SM clock for GPU %s", uuid)
		require.GreaterOrEqual(t, value, int64(0))
		if firstTimestamp == 0 {
			firstTimestamp = sample.TS
		} else if sample.TS > firstTimestamp {
			t.Logf("GPU %s SM clock=%d MHz timestamps=%d,%d", uuid, value, firstTimestamp, sample.TS)
			return
		}
	}
	t.Fatalf("no advancing SM clock samples for GPU %s (first timestamp %d, last timestamp %d, last status %d)",
		uuid, firstTimestamp, lastTimestamp, lastStatus)
}

func requireCompatibilityMismatch(t *testing.T, err error) {
	t.Helper()

	var native *dcgm.Error
	require.ErrorAs(t, err, &native)
	require.EqualValues(t, dcgm.DCGM_ST_VER_MISMATCH, native.Code)
	t.Logf("native protocol mismatch (%d): %v", native.Code, err)
}

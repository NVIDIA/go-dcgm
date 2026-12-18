package tests

import (
	"testing"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

// TestDeviceInfo demonstrates getting device information from all GPUs
// This is equivalent to the deviceInfo sample
func TestDeviceInfoTest(t *testing.T) {
	cleanup, err := dcgm.Init(dcgm.Embedded)
	if err != nil {
		t.Fatalf("Failed to initialize DCGM: %v", err)
	}
	defer cleanup()

	count, err := dcgm.GetAllDeviceCount()
	if err != nil {
		t.Fatalf("Failed to get device count: %v", err)
	}

	t.Logf("Found %d devices", count)

	for i := uint(0); i < count; i++ {
		deviceInfo, err := dcgm.GetDeviceInfo(i)
		if err != nil {
			t.Errorf("Failed to get device info for GPU %d: %v", i, err)
			continue
		}

		logDeviceInfo(t, i, deviceInfo)
		checkDeviceInfo(t, i, deviceInfo)
	}
}

// logDeviceInfo logs the device information of GPU i, with the state of
// each value the GPU does not report.
func logDeviceInfo(t *testing.T, i uint, deviceInfo dcgm.Device) {
	t.Helper()

	ids := deviceInfo.Identifiers
	t.Logf("Device %d Information:", i)
	t.Logf("  GPU: %d", deviceInfo.GPU)
	t.Logf("  DCGMSupported: %v", deviceInfo.DCGMSupported)
	logReading(t, "Driver Version", ids.DriverVersionReading)
	logReading(t, "UUID", deviceInfo.UUIDReading)
	logReading(t, "Brand", ids.BrandReading)
	logReading(t, "Model", ids.ModelReading)
	logReading(t, "Serial Number", ids.SerialReading)
	logReading(t, "Vbios", ids.VbiosReading)
	logReading(t, "InforomImage Version", ids.InforomImageVersionReading)
	logReading(t, "Bus ID", deviceInfo.PCI.BusIDReading)
	logReading(t, "BAR1 (MiB)", deviceInfo.PCI.BAR1Reading)
	logReading(t, "FrameBuffer Memory (MiB)", deviceInfo.PCI.FBTotalReading)
	logReading(t, "PCIe Max Link Generation", deviceInfo.PCI.MaxLinkGeneration)
	logReading(t, "PCIe Max Link Width", deviceInfo.PCI.MaxLinkWidth)
	logReading(t, "Power (W)", deviceInfo.PowerReading)
	logReading(t, "CPUAffinity", deviceInfo.CPUAffinityReading)

	// Log P2P topology if available
	if len(deviceInfo.Topology) == 0 {
		t.Logf("  P2P Available: None")
		return
	}

	t.Logf("  P2P Available:")
	for _, topo := range deviceInfo.Topology {
		t.Logf("    GPU%d - (BusID)%s - %s", topo.GPU, topo.BusIDReading.Value, topo.Link.PCIPaths())
	}
}

// logReading logs one value, or its state when DCGM did not report it.
func logReading[T any](t *testing.T, name string, reading dcgm.Reading[T]) {
	t.Helper()

	if reading.OK() {
		t.Logf("  %s: %v", name, reading.Value)
		return
	}
	t.Logf("  %s: %s", name, reading.State)
}

// checkDeviceInfo fails the test when GPU i is missing identity values, or
// when a supported GPU has an empty, malformed, Blank or NotFound CPU
// affinity. GetDeviceInfo reads CPU affinity only for supported GPUs; DCGM can
// report it not supported or not permitted, as on a vGPU.
func checkDeviceInfo(t *testing.T, i uint, deviceInfo dcgm.Device) {
	t.Helper()

	affinity := deviceInfo.CPUAffinityReading
	if deviceInfo.DCGMSupported == "Yes" {
		switch {
		case affinity.OK() && (affinity.Value == "" || affinity.Value == "{}"):
			t.Errorf("GPU %d: CPU affinity %q, want a CPU set", i, affinity.Value)
		case affinity.State == dcgm.ValueBlank || affinity.State == dcgm.ValueNotFound:
			t.Errorf("GPU %d: CPU affinity %s, want a CPU set", i, affinity.State)
		}
	}

	if !deviceInfo.UUIDReading.OK() || deviceInfo.UUIDReading.Value == "" {
		t.Errorf("Device %d has no UUID: %+v", i, deviceInfo.UUIDReading)
	}
	if !deviceInfo.Identifiers.BrandReading.OK() || deviceInfo.Identifiers.BrandReading.Value == "" {
		t.Errorf("Device %d has no brand: %+v", i, deviceInfo.Identifiers.BrandReading)
	}
	if !deviceInfo.PCI.BusIDReading.OK() || deviceInfo.PCI.BusIDReading.Value == "" {
		t.Errorf("Device %d has no bus ID: %+v", i, deviceInfo.PCI.BusIDReading)
	}
}

// TestDeviceInfoWithConnection demonstrates connecting to a standalone hostengine
func TestDeviceInfoWithConnection(t *testing.T) {
	// Skip this test if we're not testing with a specific connection
	if testing.Short() {
		t.Skip("Skipping connection test in short mode")
	}

	connectAddr := "localhost"
	isSocket := "0"

	cleanup, err := dcgm.Init(dcgm.Standalone, connectAddr, isSocket)
	if err != nil {
		t.Skipf("Failed to connect to standalone hostengine at %s: %v", connectAddr, err)
	}
	defer cleanup()

	count, err := dcgm.GetAllDeviceCount()
	if err != nil {
		t.Fatalf("Failed to get device count: %v", err)
	}

	t.Logf("Connected to standalone hostengine, found %d devices", count)

	// Just test first device if available
	if count > 0 {
		deviceInfo, err := dcgm.GetDeviceInfo(0)
		if err != nil {
			t.Errorf("Failed to get device info for GPU 0: %v", err)
		} else {
			t.Logf("First device UUID: %s", deviceInfo.UUIDReading.Value)
		}
	}
}

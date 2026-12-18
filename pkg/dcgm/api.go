package dcgm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

var (
	dcgmInitCounter int
	// dcgmSessionGeneration identifies the native session for cleanup callbacks.
	dcgmSessionGeneration uint64
	mux                   sync.Mutex
)

// Init starts DCGM in the specified mode.
//
// The mode can be one of:
//
//   - Embedded: Start hostengine within this process.
//   - Standalone: Connect to an already running nv-hostengine.
//   - StartHostengine: Start and connect to nv-hostengine, then stop it before
//     exiting.
//
// Each successful call adds one reference and returns its cleanup function.
// Its cleanup releases that reference at most once; duplicate calls and calls
// from an ended session are ignored. Release each reference with its cleanup
// function or Shutdown, using only one method for that reference. On error,
// cleanup is nil. If the DCGM library cannot be loaded, the error is a
// *LibraryLoadError. Invalid modes return ErrInvalidMode, including during an
// active session.
func Init(m mode, args ...string) (cleanup func(), err error) {
	mux.Lock()
	defer mux.Unlock()
	if m != Embedded && m != Standalone && m != StartHostengine {
		return nil, ErrInvalidMode
	}

	if dcgmInitCounter < 0 {
		return nil, fmt.Errorf("shutdown() is called %d times, before init()", -dcgmInitCounter)
	}

	if dcgmInitCounter == 0 {
		err = initDCGM(m, args...)
		if err != nil {
			return nil, err
		}
		dcgmSessionGeneration++
	}

	dcgmInitCounter += 1

	return sessionCleanup(dcgmSessionGeneration, shutdown, "Failed to shutdown DCGM with error: `%v`"), err
}

// Shutdown releases one active reference and stops DCGM when it is the last
// reference. It returns an error if DCGM is not initialized.
func Shutdown() (err error) {
	mux.Lock()
	defer mux.Unlock()

	return shutdownLocked(shutdown)
}

// shutdownLocked releases one active reference while the caller holds mux.
func shutdownLocked(shutdownSession func() error) (err error) {
	if dcgmInitCounter <= 0 {
		return errors.New("init() needs to be called before shutdown()")
	}

	if dcgmInitCounter == 1 {
		err = shutdownSession()
	}

	dcgmInitCounter -= 1

	return
}

// sessionCleanup returns a callback that releases one reference once. It
// ignores calls after that session generation ends.
func sessionCleanup(generation uint64, shutdownSession func() error, failureFormat string) func() {
	var released bool

	return func() {
		if err := releaseSessionReference(generation, &released, shutdownSession); err != nil {
			fmt.Fprintf(os.Stderr, failureFormat, err)
		}
	}
}

// releaseSessionReference releases one reference if this callback is new and
// its session generation still has an active reference.
func releaseSessionReference(generation uint64, released *bool, shutdownSession func() error) error {
	mux.Lock()
	defer mux.Unlock()

	if *released {
		return nil
	}
	*released = true
	if generation != dcgmSessionGeneration || dcgmInitCounter <= 0 {
		return nil
	}

	return shutdownLocked(shutdownSession)
}

// dcgmSessionSymbolAvailable requires an active session as well as a loaded symbol.
func dcgmSessionSymbolAvailable(symbol string) bool {
	mux.Lock()
	defer mux.Unlock()
	return dcgmInitCounter > 0 && dcgmSymbolAvailable(symbol)
}

// GetAllDeviceCount returns the count of all GPUs in the system
func GetAllDeviceCount() (uint, error) {
	return getAllDeviceCount()
}

// GetEntityGroupEntities returns the entities of the specified group type, up to
// DCGM_ENTITY_GROUP_ENTITIES_MAX of them.
//
// The client library and hostengine must use compatible enumeration protocols.
// Incompatible pairings can return DCGM_ST_VER_MISMATCH. The DCGM 4.8 client
// retries the v2 protocol when a hostengine rejects v3; v2 holds at most 1,024 entities.
func GetEntityGroupEntities(entityGroup Field_Entity_Group) ([]uint, error) {
	return getEntityGroupEntities(entityGroup)
}

// GetSupportedDevices returns a list of DCGM-supported GPU IDs
func GetSupportedDevices() ([]uint, error) {
	return getSupportedDevices()
}

// GetDeviceInfo returns detailed information about the specified GPU.
// For a GPU DCGM supports, it also reads CPU affinity, topology, and the PCIe
// link; for any other GPU those stay Blank and Topology is nil. Each value is
// a Reading: a value DCGM reports as unavailable is a state, not an error. An
// error means a call failed or DCGM returned a malformed response. It reads
// live from the driver, without adding watches or waiting for DCGM to refresh
// watched fields.
func GetDeviceInfo(gpuID uint) (Device, error) {
	return getDeviceInfo(gpuID)
}

// GetDeviceIdentity returns a GPU's identity: its UUID, PCI bus ID, memory
// sizes, power limit, identifiers, and whether DCGM supports it. Unlike
// GetDeviceInfo it does not read CPU affinity, topology, or the PCIe link,
// so CPUAffinityReading, MaxLinkGeneration, and MaxLinkWidth are Blank and
// Topology is nil. Use it when only the identity is needed.
func GetDeviceIdentity(gpuID uint) (Device, error) {
	return getDeviceIdentity(gpuID)
}

// GetGPUStatus returns the entity status of the specified GPU
func GetGPUStatus(gpuID uint) EntityStatus {
	return getGPUStatus(gpuID)
}

// GetDeviceStatus returns current status information about the specified GPU.
// Use Int64State or Float64State to check for unavailable readings.
// DCGM can report a driver failure as a blank with status OK. In that
// case the cause is unknown. Explicit field errors accompany the other readings.
// A malformed field response returns an error.
// It reads the fields straight from the driver with DCGM_FV_FLAG_LIVE_DATA, so
// it adds no watch and does not wait for DCGM to refresh other watched fields.
func GetDeviceStatus(gpuID uint) (DeviceStatus, error) {
	return latestValuesForDevice(gpuID)
}

// GetDeviceTopology returns the topology (connectivity) information for the
// specified GPU. A peer bus ID DCGM reports as unavailable gives its state in
// P2PLink.BusIDReading. A missing field, wrong type, empty string or missing
// null terminator returns an error.
func GetDeviceTopology(gpuID uint) ([]P2PLink, error) {
	return getDeviceTopology(gpuID)
}

// WatchPidFields configures DCGM to start recording stats for GPU processes
// Must be called before GetProcessInfo.
//
// Important: The returned GroupHandle should be cleaned up by calling DestroyGroup
// when monitoring is no longer needed to prevent resource leaks.
//
// Example:
//
//	group, err := dcgm.WatchPidFields()
//	if err != nil {
//	    return err
//	}
//	defer dcgm.DestroyGroup(group)
//
//	// Use GetProcessInfo with the group...
func WatchPidFields() (GroupHandle, error) {
	return watchPidFields(time.Microsecond*time.Duration(defaultUpdateFreq), time.Second*time.Duration(defaultMaxKeepAge), defaultMaxKeepSamples)
}

// WatchPidFieldsForGroup is like WatchPidFields, but records process stats for
// the GPUs in a group the caller already created, instead of creating a new
// group. Call it before GetProcessInfo with the same group.
//
// The caller keeps ownership of the group and destroys it with DestroyGroup.
//
// Example:
//
//	group, err := dcgm.CreateGroup("pid-watch-gpus")
//	if err != nil {
//	    return err
//	}
//	defer dcgm.DestroyGroup(group)
//
//	if err := dcgm.AddToGroup(group, gpuID); err != nil {
//	    return err
//	}
//	if err := dcgm.WatchPidFieldsForGroup(group); err != nil {
//	    return err
//	}
//
//	// Use GetProcessInfo with the group...
func WatchPidFieldsForGroup(group GroupHandle) error {
	return WatchPidFieldsForGroupEx(group, time.Microsecond*time.Duration(defaultUpdateFreq), time.Second*time.Duration(defaultMaxKeepAge), defaultMaxKeepSamples)
}

// GetProcessInfo returns detailed per-GPU statistics for the specified process
func GetProcessInfo(group GroupHandle, pid uint) ([]ProcessInfo, error) {
	return getProcessInfo(group, pid)
}

// HealthCheckByGpuId performs a health check on the specified GPU.
// A successful check can return a result alongside a temporary-group cleanup error.
func HealthCheckByGpuId(gpuID uint) (DeviceHealth, error) {
	return healthCheckByGpuId(gpuID)
}

// ListenForPolicyViolations sets up monitoring for the specified policy conditions on all GPUs.
// Returns a channel that receives policy violations and any error encountered. Delivery is
// best-effort: callers must drain the returned channel promptly, or matching violations may be
// dropped for that caller. Use PolicyViolationDropCount to observe local drops.
//
// Important: The context MUST be cancelled when monitoring is no longer needed to properly
// clean up resources and prevent goroutine leaks. When the context is cancelled, the returned
// channel will be closed after local cleanup completes. Concurrent listeners are independent
// subscribers; each active listener receives matching violations instead of sharing one queue.
// Empty condition lists and unknown policy conditions return an error before registering with DCGM.
//
// Example:
//
//	ctx, cancel := context.WithCancel(context.Background())
//	defer cancel() // Ensures cleanup happens
//
//	violations, err := dcgm.ListenForPolicyViolations(ctx, dcgm.XidPolicy)
//	if err != nil {
//	    return err
//	}
//
//	for violation := range violations {
//	    // Handle violation...
//	}
func ListenForPolicyViolations(ctx context.Context, typ ...policyCondition) (<-chan PolicyViolation, error) {
	groupID := GroupAllGPUs()
	return ListenForPolicyViolationsForGroup(ctx, groupID, typ...)
}

// ListenForPolicyViolationsForGroup sets up policy monitoring for the specified GPU group.
// Returns a best-effort channel that receives policy violations and any error encountered.
//
// Important: The context MUST be cancelled when monitoring is no longer needed to properly
// clean up resources and prevent goroutine leaks. Canceling one listener only closes that
// listener's channel; surviving listeners remain registered until their contexts are canceled.
// Empty condition lists and unknown policy conditions return an error before registering with DCGM.
// See ListenForPolicyViolations for usage example.
func ListenForPolicyViolationsForGroup(ctx context.Context, group GroupHandle, typ ...policyCondition) (<-chan PolicyViolation, error) {
	return registerPolicy(ctx, group, typ...)
}

// Introspect returns memory and CPU usage statistics for the DCGM hostengine
func Introspect() (Status, error) {
	return introspect()
}

// GetVersionInfo returns build information for the DCGM client library.
// If the library or version function is unavailable, IsFeatureUnavailable
// returns true for the returned error.
func GetVersionInfo() (VersionInfo, error) {
	mux.Lock()
	defer mux.Unlock()
	return versionInfo()
}

// GetLoadedLibraryPath returns the path of the loaded DCGM client library as
// recorded by the Linux dynamic loader. The path may be relative or contain
// symlinks. The returned string remains valid after Shutdown.
// GetLoadedLibraryPath returns an error when the library has not been loaded,
// after final Shutdown, or when the platform cannot report the path.
func GetLoadedLibraryPath() (string, error) {
	mux.Lock()
	defer mux.Unlock()
	return loadedLibraryPath()
}

// GetHostengineVersionInfo returns build information for the active DCGM hostengine session.
// If the session or version function is unavailable, IsFeatureUnavailable
// returns true for the returned error.
func GetHostengineVersionInfo() (VersionInfo, error) {
	mux.Lock()
	defer mux.Unlock()
	return hostengineVersionInfo()
}

// GetErrorMeta returns metadata for a DCGM health or diagnostic error code.
// It returns nil when code is outside the range recognized by DCGM.
// DCGM must be initialized before this function is called.
func GetErrorMeta(code HealthCheckErrorCode) *ErrorMeta {
	return getErrorMeta(code)
}

// GetSupportedMetricGroups returns all supported metric groups for the specified GPU
func GetSupportedMetricGroups(gpuID uint) ([]MetricGroup, error) {
	return getSupportedMetricGroups(gpuID)
}

// GetNvLinkLinkStatus returns the status of all NVLink connections
func GetNvLinkLinkStatus() ([]NvLinkStatus, error) {
	return getNvLinkLinkStatus()
}

// GetNvLinkP2PStatus reports peer-to-peer availability between GPUs.
func GetNvLinkP2PStatus() (NvLinkP2PStatus, error) {
	return getNvLinkP2PStatus()
}

// SetPolicyForGroup configures policies with optional custom thresholds and actions for a GPU group
func SetPolicyForGroup(group GroupHandle, configs ...PolicyConfig) error {
	return setPolicyForGroupWithConfig(group, configs...)
}

// GetPolicyForGroup retrieves the current policy configuration for a GPU group
func GetPolicyForGroup(group GroupHandle) (*PolicyStatus, error) {
	return getPolicyForGroup(group)
}

// ClearPolicyForGroup clears all policy conditions for a GPU group
func ClearPolicyForGroup(group GroupHandle) error {
	return clearPolicyForGroup(group)
}

// WatchPolicyViolationsForGroup registers to receive violation notifications for a specific GPU group.
// Unlike ListenForPolicyViolationsForGroup, it does not set policy thresholds first. Delivery is
// best-effort, the context must be canceled to release resources, and canceling one watcher does
// not stop surviving watchers. Empty condition lists and unknown policy conditions return an error
// before registering with DCGM.
func WatchPolicyViolationsForGroup(ctx context.Context, group GroupHandle, typ ...PolicyCondition) (<-chan PolicyViolation, error) {
	return registerPolicyOnly(ctx, group, typ...)
}

// PolicyViolationDropCount returns the number of local policy violations dropped because
// listener channels were full. The counter is process-wide and monotonically increasing.
func PolicyViolationDropCount() uint64 {
	return policyCallbacks.dropped()
}

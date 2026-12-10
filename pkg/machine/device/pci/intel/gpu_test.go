package intel

import (
	"os"
	"testing"

	"github.com/canonical/lscompute/pkg/machine/host"
)

var clinfoFiles = []string{
	"../../../../../test_data/clinfo/intel-arc-a580.json",
	"../../../../../test_data/clinfo/intel-arc-a580-inside-snap.json",
	"../../../../../test_data/clinfo/intel-arc-b580.json",
	"../../../../../test_data/clinfo/nvidia-rtx4050+intel-uhd.json",
	"../../../../../test_data/clinfo/no-devices.json",
}

func TestParseClinfo(t *testing.T) {
	for _, clinfoFile := range clinfoFiles {
		t.Run(clinfoFile, func(t *testing.T) {
			clinfoJson, err := os.ReadFile(clinfoFile)
			if err != nil {
				t.Fatal(err)
			}
			clinfo, err := parseClinfoJson(clinfoJson)
			if err != nil {
				t.Fatal(err)
			}
			if len(clinfo.Devices) > 0 {
				if len(clinfo.Devices[0].Online) > 0 {
					t.Logf("Global memory: %d", clinfo.Devices[0].Online[0].ClDeviceGlobalMemSize)
				}
			}
		})
	}
}

const i5MachineRoot = "../../../../../test_data/machines/i5-3570k+arc-a580+gtx1080ti/machine-root"

// TestVRam_Intel verifies vRam returns the correct value for a known Intel GPU
// slot from the clinfo fixture.
func TestVRam_Intel(t *testing.T) {
	h := host.Fake(i5MachineRoot)
	// The clinfo fixture reports the Arc A580 at PCI-E, 0000:03:00.0
	got, err := vRam(h, "0000:03:00.0")
	if err != nil {
		t.Fatalf("vRam() unexpected error: %v", err)
	}
	// Expected: 8096681984 bytes as reported in the clinfo fixture.
	const want = uint64(8096681984)
	if got != want {
		t.Errorf("vRam() = %d, want %d", got, want)
	}
}

func TestVRam_Intel_NoMatch(t *testing.T) {
	// A slot that doesn't appear in the clinfo output → 0, no error.
	h := host.Fake(i5MachineRoot)
	got, err := vRam(h, "9999:99:99.9")
	if err != nil {
		t.Fatalf("vRam() unexpected error: %v", err)
	}
	if got != 0 {
		t.Errorf("vRam() = %d, expected 0 for unknown slot", got)
	}
}

func TestVRam_Intel_MissingClinfo(t *testing.T) {
	// No run/clinfo.json in empty host → error.
	h := host.Fake(t.TempDir())
	_, err := vRam(h, "0000:03:00.0")
	if err == nil {
		t.Fatal("expected error for missing clinfo.json, got nil")
	}
}

func TestVRam_Intel_EmptyDevices(t *testing.T) {
	// A clinfo.json with a devices array but no online entries → error.
	dir := t.TempDir()
	runDir := dir + "/run"
	if err := os.MkdirAll(runDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runDir+"/clinfo.json", []byte(`{"devices":[]}`), 0644); err != nil {
		t.Fatal(err)
	}
	h := host.Fake(dir)
	_, err := vRam(h, "0000:03:00.0")
	if err == nil {
		t.Fatal("expected error for empty devices list, got nil")
	}
}

func TestGpuProperties_Intel(t *testing.T) {
	h := host.Fake(i5MachineRoot)
	props, err := gpuProperties(h, "0000:03:00.0")
	if err != nil {
		t.Fatalf("gpuProperties() unexpected error: %v", err)
	}
	if props.Vram == 0 {
		t.Errorf("expected vram property, got props=%+v", props)
	}
}

func TestAdditionalProperties_IntelGpu(t *testing.T) {
	h := host.Fake(i5MachineRoot)
	props, err := AdditionalProperties(h, "0000:03:00.0", true)
	if err != nil {
		t.Fatalf("AdditionalProperties(isGpu=true) error: %v", err)
	}
	if props == nil {
		t.Fatal("expected non-nil properties for GPU")
	}
}

func TestAdditionalProperties_IntelNotGpu(t *testing.T) {
	h := host.Fake(i5MachineRoot)
	props, err := AdditionalProperties(h, "0000:03:00.0", false)
	if err != nil {
		t.Fatalf("AdditionalProperties(isGpu=false) error: %v", err)
	}
	if props != nil {
		t.Errorf("expected nil properties for non-GPU, got %v", props)
	}
}

// TestGpuProperties_Intel_Error verifies that gpuProperties propagates errors from vRam.
func TestGpuProperties_Intel_Error(t *testing.T) {
	// Empty host: no clinfo.json → vRam errors → gpuProperties errors.
	h := host.Fake(t.TempDir())
	_, err := gpuProperties(h, "0000:03:00.0")
	if err == nil {
		t.Fatal("expected error for missing clinfo fixture, got nil")
	}
}

// TestGpuProperties_Intel_NoMatch verifies that an unrecognised slot returns 0 vram without error.
func TestGpuProperties_Intel_NoMatch(t *testing.T) {
	h := host.Fake(i5MachineRoot)
	props, err := gpuProperties(h, "9999:99:99.9")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if props.Vram != 0 {
		t.Errorf("expected 0 vram for unmatched slot, got %d", props.Vram)
	}
}

// TestAdditionalProperties_Intel_GpuError verifies that an error from gpuProperties is propagated.
func TestAdditionalProperties_Intel_GpuError(t *testing.T) {
	h := host.Fake(t.TempDir())
	_, err := AdditionalProperties(h, "0000:03:00.0", true)
	if err == nil {
		t.Fatal("expected error when gpuProperties fails, got nil")
	}
}

// fakeHostWithClinfo returns a fake host that serves the given clinfo output.
func fakeHostWithClinfo(t *testing.T, clinfoJson []byte) host.Host {
	t.Helper()
	dir := t.TempDir()
	runDir := dir + "/run"
	if err := os.MkdirAll(runDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runDir+"/clinfo.json", clinfoJson, 0644); err != nil {
		t.Fatal(err)
	}
	return host.Fake(dir)
}

// TestVRam_Intel_NotFirstPlatform verifies lookup when Intel is not the first OpenCL platform.
func TestVRam_Intel_NotFirstPlatform(t *testing.T) {
	clinfoJson, err := os.ReadFile("../../../../../test_data/clinfo/nvidia-rtx4050+intel-uhd.json")
	if err != nil {
		t.Fatal(err)
	}
	h := fakeHostWithClinfo(t, clinfoJson)

	got, err := vRam(h, "0000:00:02.0")
	if err != nil {
		t.Fatalf("vRam() unexpected error: %v", err)
	}
	const want = uint64(30491443200)
	if got != want {
		t.Errorf("vRam() = %d, want %d", got, want)
	}
}

// TestVRam_Intel_FirstPlatformNoOnlineDevices verifies that an empty platform is skipped.
func TestVRam_Intel_FirstPlatformNoOnlineDevices(t *testing.T) {
	h := fakeHostWithClinfo(t, []byte(`{"devices": [
		{"online": []},
		{"online": [{"CL_DEVICE_PCI_BUS_INFO_KHR": "PCI-E, 0000:00:02.0", "CL_DEVICE_GLOBAL_MEM_SIZE": 30491443200}]}
	]}`))

	got, err := vRam(h, "0000:00:02.0")
	if err != nil {
		t.Fatalf("vRam() unexpected error: %v", err)
	}
	const want = uint64(30491443200)
	if got != want {
		t.Errorf("vRam() = %d, want %d", got, want)
	}
}

// TestVRam_Intel_NoOnlineDevices verifies an error when no platform has online devices.
func TestVRam_Intel_NoOnlineDevices(t *testing.T) {
	h := fakeHostWithClinfo(t, []byte(`{"devices": [{"online": []}, {"online": []}]}`))

	if _, err := vRam(h, "0000:00:02.0"); err == nil {
		t.Fatal("expected error when no platform has online devices, got nil")
	}
}

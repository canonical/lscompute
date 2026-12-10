package intel

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/canonical/lscompute/pkg/machine/host"
)

const clInfoTimeout = 10 * time.Second

// GpuProperties are Intel-specific GPU properties.
type GpuProperties struct {
	// Vram is the total video memory in bytes, or 0 if unknown.
	Vram uint64
}

func gpuProperties(h host.Host, slot string) (*GpuProperties, error) {
	vRamVal, err := vRam(h, slot)
	if err != nil {
		return nil, fmt.Errorf("looking up vram: %w", err)
	}

	return &GpuProperties{Vram: vRamVal}, nil
}

func vRam(h host.Host, slot string) (uint64, error) {
	/*
		For GPU vRAM information use clinfo. `clinfo --json` reports a field
		`CL_DEVICE_GLOBAL_MEM_SIZE` which corresponds to the installed hardware's vRAM.
	*/
	ctx, cancel := context.WithTimeout(context.Background(), clInfoTimeout)
	defer cancel()

	data, err := h.RunCommand(ctx, "clinfo", nil, "--json")
	if err != nil {
		return 0, fmt.Errorf("executing clinfo: %w", err)
	}

	clinfo, err := parseClinfoJson(data)
	if err != nil {
		return 0, fmt.Errorf("parsing clinfo output: %w", err)
	}
	if len(clinfo.Devices) == 0 {
		return 0, fmt.Errorf("clinfo: no devices found")
	}

	// clinfo groups devices by OpenCL platform; search all of them.
	foundOnline := false
	for _, platform := range clinfo.Devices {
		for _, clInfoDevice := range platform.Online {
			foundOnline = true
			// Search for the device with a matching PCI address
			if strings.Contains(clInfoDevice.ClDevicePciBusInfoKhr, slot) {
				return clInfoDevice.ClDeviceGlobalMemSize, nil
			}
		}
	}
	if !foundOnline {
		return 0, fmt.Errorf("clinfo: no online devices found")
	}
	return 0, nil
}

func parseClinfoJson(clinfoJson []byte) (Clinfo, error) {
	clinfo := Clinfo{}
	err := json.Unmarshal(clinfoJson, &clinfo)
	return clinfo, err
}

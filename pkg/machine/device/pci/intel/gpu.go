package intel

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/canonical/lscompute/pkg/machine/device/pci/gpu"
	"github.com/canonical/lscompute/pkg/machine/host"
)

const clInfoTimeout = 10 * time.Second

// GpuProperties are Intel-specific GPU properties.
type GpuProperties struct {
	gpu.Properties
}

func gpuProperties(h host.Host, slot string) (*GpuProperties, error) {
	vRamVal, err := vRam(h, slot)
	if err != nil {
		return nil, fmt.Errorf("looking up vram: %w", err)
	}

	return &GpuProperties{Properties: gpu.Properties{Vram: vRamVal}}, nil
}

func vRam(h host.Host, slot string) (*uint64, error) {
	/*
		For GPU vRAM information use clinfo. `clinfo --json` reports a field
		`CL_DEVICE_GLOBAL_MEM_SIZE` which corresponds to the installed hardware's vRAM.
	*/
	ctx, cancel := context.WithTimeout(context.Background(), clInfoTimeout)
	defer cancel()

	data, err := h.RunCommand(ctx, "clinfo", nil, "--json")
	if err != nil {
		return nil, fmt.Errorf("executing clinfo: %w", err)
	}

	clinfo, err := parseClinfoJson(data)
	if err != nil {
		return nil, fmt.Errorf("parsing clinfo output: %w", err)
	}
	if len(clinfo.Devices) == 0 {
		return nil, fmt.Errorf("clinfo: no devices found")
	}
	if len(clinfo.Devices[0].Online) == 0 {
		return nil, fmt.Errorf("clinfo: no online devices found")
	}

	var vramValue *uint64 = nil
	// Search for the device with a matching PCI address
	for _, clInfoDevice := range clinfo.Devices[0].Online {
		if strings.Contains(clInfoDevice.ClDevicePciBusInfoKhr, slot) {
			vram := clInfoDevice.ClDeviceGlobalMemSize
			vramValue = &vram
		}
	}
	return vramValue, nil
}

func parseClinfoJson(clinfoJson []byte) (Clinfo, error) {
	clinfo := Clinfo{}
	err := json.Unmarshal(clinfoJson, &clinfo)
	return clinfo, err
}

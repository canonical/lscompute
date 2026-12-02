package nvidia

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/canonical/lscompute/pkg/machine/device/pci/gpu"
	"github.com/canonical/lscompute/pkg/machine/host"
)

const nvidiaSmiTimeout = 30 * time.Second

// GpuProperties are NVIDIA-specific GPU properties.
type GpuProperties struct {
	gpu.Properties
	ComputeCapability string
	DriverVersion     string
}

func gpuProperties(h host.Host, slot string) (*GpuProperties, error) {
	properties := &GpuProperties{}

	vRamVal, err := vRam(h, slot)
	if err != nil {
		return nil, fmt.Errorf("looking up vram: %w", err)
	}
	properties.Vram = vRamVal

	properties.ComputeCapability, err = computeCapability(h, slot)
	if err != nil {
		return nil, fmt.Errorf("looking up compute capability: %w", err)
	}

	properties.DriverVersion, err = driverVersion(h, slot)
	if err != nil {
		return nil, fmt.Errorf("looking up driver version: %w", err)
	}

	return properties, nil
}

func vRam(h host.Host, slot string) (*uint64, error) {
	/*
		Nvidia: LANG=C nvidia-smi --query-gpu=memory.total --format=csv,noheader,nounits

		$ nvidia-smi --id=00000000:01:00.0 --query-gpu=memory.total --format=csv,noheader
		4096 MiB
	*/
	ctx, cancel := context.WithTimeout(context.Background(), nvidiaSmiTimeout)
	defer cancel()
	output, err := h.RunCommand(ctx, "nvidia-smi", []string{"LANG=C"},
		"--id="+slot, "--query-gpu=memory.total", "--format=csv,noheader")
	if err != nil {
		return nil, fmt.Errorf("executing nvidia-smi: %w", err)
	}
	return parseVramAmount(strings.TrimSpace(string(output)))
}

func parseVramAmount(smiOutputString string) (*uint64, error) {
	if smiOutputString == "[N/A]" {
		return nil, nil
	}

	valueStr, unit, hasUnit := strings.Cut(smiOutputString, " ")
	vramValue, err := strconv.ParseUint(valueStr, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parsing nvidia-smi output: %w", err)
	}

	if hasUnit {
		switch unit {
		case "KiB":
			vramValue = vramValue * 1024
		case "MiB":
			vramValue = vramValue * 1024 * 1024
		case "GiB":
			vramValue = vramValue * 1024 * 1024 * 1024
		}
	}

	return &vramValue, nil
}

func computeCapability(h host.Host, slot string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), nvidiaSmiTimeout)
	defer cancel()
	output, err := h.RunCommand(ctx, "nvidia-smi", []string{"LANG=C"},
		"--id="+slot, "--query-gpu=compute_cap", "--format=csv,noheader")
	if err != nil {
		return "", fmt.Errorf("executing nvidia-smi: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

func driverVersion(h host.Host, slot string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), nvidiaSmiTimeout)
	defer cancel()
	output, err := h.RunCommand(ctx, "nvidia-smi", []string{"LANG=C"},
		"--id="+slot, "--query-gpu=driver_version", "--format=csv,noheader")
	if err != nil {
		return "", fmt.Errorf("executing nvidia-smi: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

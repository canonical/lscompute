package amd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/canonical/lscompute/pkg/machine/host"
)

type gpuType uint8

const (
	Discrete   gpuType = 0
	Integrated gpuType = 1
	Unknown    gpuType = 2
)

// GpuProperties are AMD-specific GPU properties.
type GpuProperties struct {
	// Vram is video memory in bytes, including GTT for integrated GPUs, or 0 if unknown.
	Vram uint64
	// Microarchitecture is the gfx target, e.g. "gfx1032".
	Microarchitecture string
}

func gpuProperties(h host.Host, slot string) (*GpuProperties, error) {
	properties := &GpuProperties{}
	gpuType, err := detectGpuType(h, slot)
	if err != nil {
		gpuType = Unknown
		fmt.Fprintf(os.Stderr, "warning: unable to detect GPU type: %v\n", err)
	}
	vRamVal, err := vRam(h, slot, gpuType)
	if err != nil {
		return nil, fmt.Errorf("looking up vram: %w", err)
	}
	properties.Vram = vRamVal

	properties.Microarchitecture, err = gfxArchitecture(h, slot)
	if err != nil {
		return nil, fmt.Errorf("looking up gfx architecture: %w", err)
	}

	return properties, nil
}

func vRam(h host.Host, slot string, gpuType gpuType) (uint64, error) {
	vram, err := readMemoryFromSystemFile(h, slot, "mem_info_vram_total")
	if err != nil {
		return 0, err
	}
	if gpuType == Integrated {
		gtt, err := readMemoryFromSystemFile(h, slot, "mem_info_gtt_total")
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return vram, nil
			}
			return 0, fmt.Errorf("looking up gtt: %w", err)
		}
		vram += gtt
	}
	return vram, nil
}

func readMemoryFromSystemFile(h host.Host, slot, name string) (uint64, error) {
	path := filepath.Join("sys/bus/pci/devices", slot, name)
	data, err := fs.ReadFile(h.FS(), path)
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", path, err)
	}
	dataStr := strings.TrimSpace(string(data))
	value, err := strconv.ParseUint(dataStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parsing %s: %w", path, err)
	}
	return value, nil
}

func detectGpuType(h host.Host, slot string) (gpuType, error) {
	const idsFlagsFusion = 0x1
	entries, err := fs.ReadDir(h.FS(), "sys/class/drm")
	if err != nil {
		return Unknown, err
	}
	for _, entry := range entries {
		// search for the render node corresponding to the given PCI slot, e.g. /sys/class/drm/renderD128
		// it is a symlink to the actual PCI device
		name := entry.Name()
		if !strings.HasPrefix(name, "renderD") {
			continue
		}
		if _, err := strconv.ParseUint(strings.TrimPrefix(name, "renderD"), 10, 32); err != nil {
			continue
		}
		device, err := h.EvalSymlinks(filepath.Join("sys/class/drm", name, "device"))
		if err != nil || filepath.Base(device) != slot {
			continue
		}
		// Query the corresponding render node, e.g. /dev/dri/renderD128.
		path := filepath.Join("dev/dri", name)
		reader, ok := h.(host.AMDGPUDeviceFlagReader)
		if !ok {
			return Unknown, fmt.Errorf("host does not support AMDGPU device flag queries")
		}
		flags, err := reader.AMDGPUDeviceFlags(path)
		if err != nil {
			return Unknown, fmt.Errorf("querying %s: %w", path, err)
		}
		if flags&idsFlagsFusion != 0 {
			return Integrated, nil
		}
		return Discrete, nil
	}
	return Unknown, fmt.Errorf("render node not found for pci slot %s", slot)
}

func gfxArchitecture(h host.Host, slot string) (string, error) {
	nodesDir := "sys/class/kfd/kfd/topology/nodes"
	files, err := fs.ReadDir(h.FS(), nodesDir)
	if err != nil {
		return "", err
	}

	for _, file := range files {
		if file.IsDir() {
			propertiesPath := filepath.Join(nodesDir, file.Name(), "properties")
			data, err := fs.ReadFile(h.FS(), propertiesPath)
			if err != nil {
				continue // skip this node if we can't read its properties
			}

			nodeMatchesDevice := false
			var nodeGfxTargetVersion string
			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(line, "drm_render_minor") {
					pciSlot, err := getAmdGpuPciSlot(h, line)
					if err != nil {
						break
					}
					if pciSlot != slot {
						break
					}
					nodeMatchesDevice = true
				} else if strings.HasPrefix(line, "gfx_target_version") {
					nodeGfxTargetVersion, err = parseGfxTargetVersion(line)
					if err != nil {
						break
					}
				}
			}

			if nodeMatchesDevice && len(nodeGfxTargetVersion) > 0 {
				return nodeGfxTargetVersion, nil
			}

		}
	}
	return "", fmt.Errorf("gfx_target_version not found for device with pci slot %s", slot)
}

func getAmdGpuPciSlot(h host.Host, drmRenderMinor string) (string, error) {
	parts := strings.Split(drmRenderMinor, " ")
	if len(parts) == 2 {
		renderMinor := parts[1]
		// EvalSymlinks uses io/fs convention (no leading slash)
		symlinkPath := filepath.Join("sys/class/drm/renderD"+renderMinor, "device")
		resolvedPath, err := h.EvalSymlinks(symlinkPath)
		if err != nil {
			return "", err
		}
		// The resolved path ends in the PCI slot name (e.g. "sys/bus/pci/devices/0000:03:00.0")
		pciSlot := filepath.Base(resolvedPath)
		return pciSlot, nil
	} else {
		return "", fmt.Errorf("unexpected format for drm_render_minor: %s", drmRenderMinor)
	}
}

func parseGfxTargetVersion(gfxTargetVersionLine string) (string, error) {
	parts := strings.Split(gfxTargetVersionLine, " ")
	if len(parts) == 2 {
		if parts[1] == "0" {
			return "", fmt.Errorf("gfx_target_version is invalid for this device")
		}
		gfxTargetVersion := parts[1]
		deviceLower := strings.ToLower(gfxTargetVersion)
		if len(deviceLower) < 6 {
			return "", fmt.Errorf("gfx_target_version has an unexpected format: %s", gfxTargetVersion)
		}

		majorInt, err := strconv.Atoi(deviceLower[0:2])
		if err != nil {
			return "", fmt.Errorf("parsing major version from gfx_target_version: %w", err)
		}
		major := strconv.Itoa(majorInt)

		minorInt, err := strconv.Atoi(deviceLower[2:4])
		if err != nil {
			return "", fmt.Errorf("parsing minor version from gfx_target_version: %w", err)
		}
		minor := strconv.Itoa(minorInt)

		revisionInt, err := strconv.Atoi(deviceLower[4:6])
		if err != nil {
			return "", fmt.Errorf("parsing revision from gfx_target_version: %w", err)
		}
		revision := strconv.Itoa(revisionInt)

		arch := "gfx" + major + minor + revision
		return arch, nil
	}
	return "", fmt.Errorf("unexpected format for gfx_target_version: %s", gfxTargetVersionLine)
}

package host

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	snapStoragePath = "/var/lib/snapd/snaps"
)

type realHost struct{}

func (realHost) FS() fs.FS { return os.DirFS("/") }

func (realHost) EvalSymlinks(path string) (string, error) {
	abs, err := filepath.EvalSymlinks(filepath.Join("/", path))
	if err != nil {
		return "", err
	}
	rel := strings.TrimPrefix(abs, "/")
	if rel == "" {
		rel = "." // io/fs convention for root
	}
	return rel, nil
}

func (realHost) AMDGPUDeviceFlags(path string) (uint64, error) {
	file, err := os.Open(filepath.Join("/", path))
	if err != nil {
		return 0, err
	}
	defer file.Close()

	const (
		amdgpuInfoDevInfo = 0x16 // AMDGPU_INFO_DEV_INFO
		// AMD DRM request codes, see the kernel headers
		// include/uapi/drm/drm.h and include/uapi/drm/amdgpu_drm.h
		drmIoctlWrite       = 1 << 30
		drmIoctlSize32      = 32 << 16
		drmIoctlTypeD       = 'd' << 8
		drmAmdgpuInfoNumber = 0x45

		// DRM_IOCTL_AMDGPU_INFO with the 32-byte drm_amdgpu_info request.
		ioctlAmdgpuInfo = drmIoctlWrite | drmIoctlSize32 | drmIoctlTypeD | drmAmdgpuInfoNumber
	)
	// Matches the kernel's drm_amdgpu_info request layout.
	type amdgpuInfo struct {
		returnPointer uint64
		returnSize    uint32
		query         uint32
		_             [16]byte
	}
	// Field order through ids_flags matches drm_amdgpu_info_device in the DRM UAPI.
	type amdgpuInfoDevice struct {
		deviceID, chipRev, externalRev, pciRev   uint32
		family, numShaderEngines                 uint32
		numShaderArraysPerEngine, gpuCounterFreq uint32
		maxEngineClock, maxMemoryClock           uint64
		cuActiveNumber, cuAOMask                 uint32
		cuBitmap                                 [4][4]uint32
		enabledRBPipesMask, numRBPipes           uint32
		numHWGFXContexts, pcieGen                uint32
		idsFlags                                 uint64
	}
	var data [512]byte
	var pinned runtime.Pinner
	// The kernel receives this buffer's address as an integer in the request.
	pinned.Pin(&data[0])
	defer pinned.Unpin()
	info := amdgpuInfo{
		returnPointer: uint64(uintptr(unsafe.Pointer(&data[0]))),
		returnSize:    uint32(len(data)),
		query:         amdgpuInfoDevInfo,
	}
	// Ask the driver to write device information into data.
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, file.Fd(), ioctlAmdgpuInfo, uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(&data)
	if errno != 0 {
		return 0, errno
	}
	idsFlagsOffset := unsafe.Offsetof(amdgpuInfoDevice{}.idsFlags)
	return binary.NativeEndian.Uint64(data[idsFlagsOffset:]), nil
}

func (realHost) RunCommand(ctx context.Context, name string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return cmd.Output()
}

func (realHost) DirStat(path string) (*DirStat, error) {
	var st unix.Statfs_t
	fullPath := filepath.Join("/", path)
	if err := unix.Statfs(fullPath, &st); err != nil {
		return nil, fmt.Errorf("statfs %s: %w", path, err)
	}
	return &DirStat{
		Total:     st.Blocks * uint64(st.Bsize),
		Available: st.Bavail * uint64(st.Bsize),
	}, nil
}

// GetMountPoint retrieves the actual mountpoint for a given path by parsing the
// host's mount table.
//
// It reads /proc/1/mounts (PID 1, the host init) rather than /proc/mounts
// (a.k.a. /proc/self/mounts). When lscompute runs inside a strict snap, the
// process has its own mount namespace in which the host root "/" is not present
// and /var/lib/snapd/snaps appears as a bind mount; parsing /proc/self/mounts
// there would report /var/lib/snapd/snaps instead of the real host mountpoint.
// PID 1 lives in the host's root mount namespace, so its mount table reflects
// the real filesystem layout. On a non-snap host /proc/1/mounts is equivalent
// to /proc/self/mounts. Reading another PID's mount table requires the
// mount-observe interface under confinement.
func (realHost) GetMountPoint(path string) (string, error) {
	file, err := os.Open("/proc/1/mounts")
	if err != nil {
		return "", err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var longestMatch string
	for scanner.Scan() {
		parts := strings.Fields(scanner.Text())
		if len(parts) < 2 {
			continue
		}
		mountPoint := parts[1]
		// Find the longest matching mountpoint (most specific). Ensure we match a full path segment.
		if (mountPoint == "/" || path == mountPoint || strings.HasPrefix(path, mountPoint+"/")) && len(mountPoint) > len(longestMatch) {
			longestMatch = mountPoint
		}
	}

	if err := scanner.Err(); err != nil {
		return "", err
	}

	if longestMatch == "" {
		return "", fmt.Errorf("mountpoint not found for %s", path)
	}
	return longestMatch, nil
}

func (realHost) GetDirectories() []string {
	return []string{snapStoragePath}
}

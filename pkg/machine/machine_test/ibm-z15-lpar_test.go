package machine_test

import (
	"github.com/canonical/lscompute/pkg/machine"
	"github.com/canonical/lscompute/pkg/machine/cpu"
	"github.com/canonical/lscompute/pkg/machine/disk"
	"github.com/canonical/lscompute/pkg/machine/memory"
)

func init() {
	register("ibm-z15-lpar", machine.Machine{
		CPUs: []cpu.CPU{
			{
				Architecture:   "s390x",
				ManufacturerId: "IBM/S390",
				Features:       []string{"esan3", "zarch", "stfle", "msa", "ldisp", "eimm", "dfp", "edat", "etf3eh", "highgprs", "te", "vx", "vxd", "vxe", "gs", "vxe2", "vxp", "sort", "dflt", "pcimio", "sie"},
				MachineType:    "8561",
			},
		},
		Memory: memory.Memory{TotalRam: 33645318144, TotalSwap: 8589930496},
		Disk: []disk.Disk{
			{MountPoint: new("/"), Path: "/fakehost/var/lib/snapd/snaps", Total: 214748364800, Available: 53687091200},
		},
	})
}

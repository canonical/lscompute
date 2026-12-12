package cpu

type CPU struct {
	Architecture string

	// amd64
	ManufacturerId string
	Flags          []string

	// arm64
	ImplementerId uint64
	PartNumber    uint64
	Features      []string

	// riscv64
	Isa []string

	// s390x (also uses ManufacturerId and Features)
	MachineType string
}

// procCpuInfo contains general information about a system CPU found in /proc/cpuinfo.
type procCpuInfo struct {
	Processor    int64 // %d - kernel defines it as long long
	Architecture string

	// amd64
	ManufacturerId string
	BrandString    string
	Flags          []string

	// arm64
	ModelName     *string  // %s
	BogoMips      float64  // %lu.%02lu
	Features      []string // space separated strings
	ImplementerId uint64   // 0x%02x
	//Architecture  uint64   // constant int
	Variant    uint64 // 0x%x
	PartNumber uint64 // 0x%03x
	Revision   uint64 // %d

	// riscv64
	Isa []string // underscore separated strings

	// s390x (also uses ManufacturerId and Features)
	MachineType string // %04X
}

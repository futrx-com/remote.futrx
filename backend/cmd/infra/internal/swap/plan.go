// Package swap provisions a swap file on hosts with little or no swap.
//
// Running several dev servers at once produces a large, short-lived RSS spike
// — on the order of 5x steady state for a second or two. On a box with no
// swap that transient peak trips the OOM killer and takes the dev servers
// down. A modest swap file lets the kernel absorb the spike instead.
//
// The size is sized from installed RAM, free disk and total disk, and the
// whole thing is skipped when there is no meaningful room. Existing
// operator-configured swap is left untouched. All sizes are MiB.
package swap

// Config holds the sizing bounds and the files swap provisioning touches.
type Config struct {
	// MinMiB is the smallest swap worth creating, and the existing swap that
	// counts as already configured.
	MinMiB int
	// MaxMiB caps the swap file however much RAM and disk are available.
	MaxMiB int
	// File is the swap file path.
	File string
	// Fstab is where the swap file is made persistent.
	Fstab string
	// SwappinessConf is the sysctl drop-in that keeps swap a spike buffer.
	SwappinessConf string
	// Meminfo is read for installed RAM and active swap.
	Meminfo string
}

// DefaultConfig returns the production bounds and paths.
func DefaultConfig() Config {
	return Config{
		MinMiB:         512,
		MaxMiB:         8192,
		File:           "/swapfile",
		Fstab:          "/etc/fstab",
		SwappinessConf: "/etc/sysctl.d/60-futrx-swappiness.conf",
		Meminfo:        "/proc/meminfo",
	}
}

// Plan returns the swap file size to create, or 0 to do nothing: meaningful
// swap already exists, the disk cannot spare MinMiB after its reserve, or the
// fitted size rounds below MinMiB.
func Plan(cfg Config, ramMiB, existingMiB, freeMiB, totalMiB int) int {
	// Respect an operator who already configured swap — never stack on top.
	if existingMiB >= cfg.MinMiB {
		return 0
	}
	allowed := freeMiB - reserveMiB(totalMiB)
	if allowed < cfg.MinMiB {
		return 0
	}
	target := min(desiredMiB(cfg, ramMiB), allowed)
	target = roundDownMiB(target)
	if target < cfg.MinMiB {
		return 0
	}
	return target
}

// desiredMiB is the ideal swap for a memory-spike workload before any disk
// constraint: 2x RAM up to 2 GiB, 1x RAM up to 8 GiB, otherwise MaxMiB, and
// never more than MaxMiB.
func desiredMiB(cfg Config, ramMiB int) int {
	desired := cfg.MaxMiB
	switch {
	case ramMiB <= 2048:
		desired = ramMiB * 2
	case ramMiB <= 8192:
		desired = ramMiB
	}
	return min(desired, cfg.MaxMiB)
}

// reserveMiB is the free disk never handed to swap: the larger of 2 GiB or
// 20% of the filesystem.
func reserveMiB(totalMiB int) int {
	return max(totalMiB/5, 2048)
}

// roundDownMiB rounds down to a whole 512 MiB.
func roundDownMiB(sizeMiB int) int {
	return sizeMiB / 512 * 512
}

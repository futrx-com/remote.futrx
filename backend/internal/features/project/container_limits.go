package project

import (
	"regexp"
	"strconv"
	"strings"
)

// ContainerLimits holds CPU, memory, and disk overrides for one container.
type ContainerLimits struct {
	CPU    string `json:"cpu,omitempty"`
	Memory string `json:"memory,omitempty"`
	Disk   string `json:"disk,omitempty"`
}

var resourceSizePattern = regexp.MustCompile(`^[1-9][0-9]*(MiB|GiB|TiB)$`)

// Normalized trims and validates CPU, memory, and disk overrides.
func (limits ContainerLimits) Normalized() (ContainerLimits, error) {
	limits.CPU = strings.TrimSpace(limits.CPU)
	limits.Memory = strings.TrimSpace(limits.Memory)
	limits.Disk = strings.TrimSpace(limits.Disk)
	if limits.CPU != "" {
		cores, err := strconv.Atoi(limits.CPU)
		if err != nil || cores < 1 || cores > 256 {
			return ContainerLimits{}, ErrInvalidLimits
		}
	}
	if limits.Memory != "" && !resourceSizePattern.MatchString(limits.Memory) {
		return ContainerLimits{}, ErrInvalidLimits
	}
	if limits.Disk != "" && !resourceSizePattern.MatchString(limits.Disk) {
		return ContainerLimits{}, ErrInvalidLimits
	}
	return limits, nil
}

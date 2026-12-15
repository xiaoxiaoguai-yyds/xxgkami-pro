//go:build !linux

package service

// Non-Linux hosts (local Windows development) report zero for the host-level
// gauges; the Go runtime heap numbers are still reported by System().
func hostCPUUsage() float64 { return 0 }

func hostMemory() (usedMB, totalMB, percent float64) { return 0, 0, 0 }

func hostDiskUsage() (usedGB, totalGB, percent float64) { return 0, 0, 0 }

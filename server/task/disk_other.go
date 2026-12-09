//go:build !linux

package task

func diskUsagePercent(dir string) int { return -1 }
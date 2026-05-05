package common

// ScaledByCPU returns cpuCores*perCore, floored at minTotal. cpuCores is treated as at least 1; negative perCore is treated as 0.
func ScaledByCPU(cpuCores int, perCore int, minTotal int) int {
	if cpuCores < 1 {
		cpuCores = 1
	}
	if perCore < 0 {
		perCore = 0
	}
	total := cpuCores * perCore
	if total < minTotal {
		total = minTotal
	}
	return total
}

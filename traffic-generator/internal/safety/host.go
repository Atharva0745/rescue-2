package safety

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type HostStatus struct {
	CPUPercent float64
	RAMPercent float64
	SwapUsedKB uint64
}

func ProcessCPUPercent(startTicks uint64, startAt time.Time) (float64, uint64, error) {
	stat, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0, startTicks, err
	}
	fields := strings.Fields(string(stat))
	if len(fields) < 15 {
		return 0, startTicks, fmt.Errorf("unexpected /proc/self/stat format")
	}
	user, _ := strconv.ParseUint(fields[13], 10, 64)
	system, _ := strconv.ParseUint(fields[14], 10, 64)
	total := user + system
	elapsed := time.Since(startAt).Seconds()
	if elapsed <= 0 {
		return 0, total, nil
	}
	percent := 100 * float64(total-startTicks) / (elapsed * 100)
	return percent, total, nil
}

func ReadHostStatus(previousIdle, previousTotal uint64) (HostStatus, uint64, uint64, error) {
	status := HostStatus{}
	stat, err := os.ReadFile("/proc/stat")
	if err == nil {
		for _, line := range strings.Split(string(stat), "\n") {
			fields := strings.Fields(line)
			if len(fields) > 4 && fields[0] == "cpu" {
				values := make([]uint64, 0, len(fields)-1)
				for _, field := range fields[1:] {
					value, _ := strconv.ParseUint(field, 10, 64)
					values = append(values, value)
				}
				var total uint64
				for _, value := range values {
					total += value
				}
				idle := values[3]
				if len(values) > 4 {
					idle += values[4]
				}
				if previousTotal != 0 {
					totalDelta := total - previousTotal
					idleDelta := idle - previousIdle
					if totalDelta > 0 {
						status.CPUPercent = 100 * (1 - float64(idleDelta)/float64(totalDelta))
					}
				}
				previousIdle, previousTotal = idle, total
				break
			}
		}
	}

	mem, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return status, previousIdle, previousTotal, err
	}
	values := map[string]uint64{}
	for _, line := range strings.Split(string(mem), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			value, _ := strconv.ParseUint(fields[1], 10, 64)
			values[fields[0]] = value
		}
	}
	total := values["MemTotal:"]
	available := values["MemAvailable:"]
	if total > 0 {
		status.RAMPercent = 100 * float64(total-available) / float64(total)
	}
	status.SwapUsedKB = values["SwapTotal:"] - values["SwapFree:"]
	return status, previousIdle, previousTotal, nil
}

func Check(status HostStatus, previousSwap uint64) error {
	return CheckWithThresholds(status, previousSwap, 85, 80, true)
}

func CheckWithThresholds(status HostStatus, previousSwap uint64, cpuLimit, ramLimit float64, abortOnSwapGrowth bool) error {
	if status.CPUPercent > cpuLimit {
		return fmt.Errorf("host CPU %.1f%% exceeds %.1f%%", status.CPUPercent, cpuLimit)
	}
	if status.RAMPercent > ramLimit {
		return fmt.Errorf("host RAM %.1f%% exceeds %.1f%%", status.RAMPercent, ramLimit)
	}
	if abortOnSwapGrowth && status.SwapUsedKB > previousSwap {
		return fmt.Errorf("host swap grew from %d KB to %d KB", previousSwap, status.SwapUsedKB)
	}
	return nil
}

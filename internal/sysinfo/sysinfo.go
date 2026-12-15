package sysinfo

import (
	"bufio"
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Info 是一次服务器状态快照。
type Info struct {
	CPUModel     string
	CPUCores     int
	CPUPercent   float64
	Load1        float64
	Load5        float64
	Load15       float64
	MemTotal     uint64
	MemAvailable uint64
	MemFree      uint64
	MemCached    uint64
	ProcessRSS   uint64
	DiskTotal    uint64
	DiskUsed     uint64
	Uptime       time.Duration
}

// Collect 采集服务器状态；单次采样约 150ms 用于计算 CPU 使用率。
// 读取失败的项保持零值，不影响其他指标。
func Collect(ctx context.Context) Info {
	info := Info{CPUCores: runtime.NumCPU()}
	info.CPUModel = cpuModel()
	info.MemTotal, info.MemAvailable, info.MemFree, info.MemCached = memInfo()
	info.ProcessRSS = processRSS()
	info.DiskTotal, info.DiskUsed = diskUsage("/")
	info.Uptime = uptime()
	info.Load1, info.Load5, info.Load15 = loadAvg()

	first, ok1 := cpuTimes()
	if ok1 {
		select {
		case <-ctx.Done():
			return info
		case <-time.After(150 * time.Millisecond):
		}
		if second, ok2 := cpuTimes(); ok2 {
			info.CPUPercent = cpuPercent(first, second)
		}
	}
	return info
}

type cpuSample struct {
	idle  uint64
	total uint64
}

func cpuTimes() (cpuSample, bool) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuSample{}, false
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)[1:]
		var total, idle uint64
		for i, raw := range fields {
			v, err := strconv.ParseUint(raw, 10, 64)
			if err != nil {
				return cpuSample{}, false
			}
			total += v
			// 第 3、4 项为 idle/iowait（索引 3、4）。
			if i == 3 || i == 4 {
				idle += v
			}
		}
		return cpuSample{idle: idle, total: total}, true
	}
	return cpuSample{}, false
}

func cpuPercent(a, b cpuSample) float64 {
	if b.total <= a.total {
		return 0
	}
	totalDelta := float64(b.total - a.total)
	idleDelta := float64(b.idle - a.idle)
	if idleDelta > totalDelta {
		idleDelta = totalDelta
	}
	return (totalDelta - idleDelta) / totalDelta * 100
}

func cpuModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := scanner.Text()
		if i := strings.IndexByte(line, ':'); i > 0 {
			key := strings.TrimSpace(line[:i])
			if key == "model name" || key == "Model" || key == "Hardware" {
				return strings.TrimSpace(line[i+1:])
			}
		}
	}
	return ""
}

func memInfo() (total, available, free, cached uint64) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, 0, 0
	}
	var sreclaimable uint64
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		v, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch strings.TrimSuffix(fields[0], ":") {
		case "MemTotal":
			total = v * 1024
		case "MemAvailable":
			available = v * 1024
		case "MemFree":
			free = v * 1024
		case "Cached":
			cached = v * 1024
		case "SReclaimable":
			sreclaimable = v * 1024
		}
	}
	cached += sreclaimable
	return total, available, free, cached
}

func processRSS() uint64 {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[0] == "VmRSS:" {
			if v, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
				return v * 1024
			}
		}
	}
	return 0
}

func uptime() time.Duration {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	sec, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return time.Duration(sec * float64(time.Second))
}

func loadAvg() (l1, l5, l15 float64) {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return 0, 0, 0
	}
	l1, _ = strconv.ParseFloat(fields[0], 64)
	l5, _ = strconv.ParseFloat(fields[1], 64)
	l15, _ = strconv.ParseFloat(fields[2], 64)
	return l1, l5, l15
}

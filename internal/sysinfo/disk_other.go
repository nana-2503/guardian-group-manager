//go:build !linux

package sysinfo

// diskUsage 在非 Linux 平台不采集磁盘信息。
func diskUsage(string) (total, used uint64) {
	return 0, 0
}

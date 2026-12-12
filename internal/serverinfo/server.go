package serverinfo

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

type Stats struct{ Hostname, OSArch, CPU, Memory, Disk string }

func Read() Stats {
	host, _ := os.Hostname()
	return Stats{Hostname: fallback(host, "نامشخص"), OSArch: runtime.GOOS + "/" + runtime.GOARCH, CPU: fmt.Sprintf("%d هسته در دسترس", runtime.NumCPU()), Memory: memoryInfo(), Disk: diskInfo(".")}
}
func memoryInfo() string {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return "نامشخص"
	}
	var total, available uint64
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			total = v
		case "MemAvailable:":
			available = v
		}
	}
	if total == 0 {
		return "نامشخص"
	}
	used := total - available
	return fmt.Sprintf("%s / %s", gib(used*1024), gib(total*1024))
}
func diskInfo(path string) string {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return "نامشخص"
	}
	total := st.Blocks * uint64(st.Bsize)
	free := st.Bavail * uint64(st.Bsize)
	return fmt.Sprintf("%s آزاد از %s", gib(free), gib(total))
}
func gib(n uint64) string { return fmt.Sprintf("%.1f GB", float64(n)/(1024*1024*1024)) }
func fallback(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

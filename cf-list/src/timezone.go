package main

import (
	"os"
	"strconv"
	"strings"
	"time"

	_ "time/tzdata" // 把时区库编进二进制，路由器没装 zoneinfo 也能用 IANA 名称
)

// applyTimezone 让 Go 用和路由器一致的本地时间。
// Go 不认 POSIX TZ 字符串（如 CST-8），procd 启动的进程默认也没有 TZ，
// 所以按 TZ → system.zonename → TZ_OFFSET → /etc/TZ 的顺序兜底。
func applyTimezone() {
	if tz := strings.TrimSpace(os.Getenv("TZ")); tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			time.Local = loc
			return
		}
	}
	if name := systemZoneName(); name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			time.Local = loc
			return
		}
	}
	if off, ok := parseOffsetString(os.Getenv("TZ_OFFSET")); ok {
		time.Local = time.FixedZone("", off)
		return
	}
	if off, ok := etcTZOffset(); ok {
		time.Local = time.FixedZone("", off)
	}
}

// systemZoneName 从 /etc/config/system 里取 option zonename（如 Asia/Shanghai）
func systemZoneName() string {
	b, err := os.ReadFile("/etc/config/system")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := splitUCILine(strings.TrimSpace(line))
		if len(f) >= 3 && f[0] == "option" && f[1] == "zonename" {
			return f[2]
		}
	}
	return ""
}

// parseOffsetString 解析 +0800 / -0530
func parseOffsetString(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 5 || (s[0] != '+' && s[0] != '-') {
		return 0, false
	}
	h, err1 := strconv.Atoi(s[1:3])
	m, err2 := strconv.Atoi(s[3:5])
	if err1 != nil || err2 != nil || h > 23 || m > 59 {
		return 0, false
	}
	off := h*3600 + m*60
	if s[0] == '-' {
		off = -off
	}
	return off, true
}

// etcTZOffset 解析 /etc/TZ 里的 POSIX 时区串（如 CST-8、UTC0、CET-1CEST,...）。
// 只取标准时间偏移、忽略夏令时规则，没有 zonename 时用作兜底。
func etcTZOffset() (int, bool) {
	b, err := os.ReadFile("/etc/TZ")
	if err != nil {
		return 0, false
	}
	return parsePosixTZ(strings.TrimSpace(string(b)))
}

func parsePosixTZ(s string) (int, bool) {
	i := 0
	for i < len(s) && ((s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z')) {
		i++
	}
	if i < 3 {
		return 0, false
	}
	rest := s[i:]
	if rest == "" {
		return 0, false
	}

	// POSIX 的偏移是"西为正"：CST-8 表示 UTC+8
	west := 1
	if rest[0] == '+' {
		rest = rest[1:]
	} else if rest[0] == '-' {
		west = -1
		rest = rest[1:]
	}
	if rest == "" || rest[0] < '0' || rest[0] > '9' {
		return 0, true // 只有名字，按 UTC
	}

	var nums []int
	for k := 0; k < 3; k++ {
		j := 0
		for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
			j++
		}
		if j == 0 {
			break
		}
		n, err := strconv.Atoi(rest[:j])
		if err != nil {
			return 0, false
		}
		nums = append(nums, n)
		rest = rest[j:]
		if rest == "" || rest[0] != ':' {
			break
		}
		rest = rest[1:]
	}
	off := nums[0] * 3600
	if len(nums) > 1 {
		off += nums[1] * 60
	}
	if len(nums) > 2 {
		off += nums[2]
	}
	return -west * off, true
}

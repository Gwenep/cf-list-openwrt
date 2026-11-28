package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultConfigPath = "/etc/config/cf_list"

// 默认公网 IP 查询源（与桌面版 update_cf_list.py 保持一致）
var defaultV4Providers = []string{
	"https://api.ip.sb/ip",
	"https://ipinfo.io/ip",
	"https://icanhazip.com",
	"https://checkip.amazonaws.com",
}

var defaultV6Providers = []string{
	"https://api6.ip.sb/ip",
	"https://ipv6.icanhazip.com",
	"https://ifconfig.co/ip",
}

type Config struct {
	Enabled    bool
	AccountID  string
	ListID     string
	APIToken   string
	Comment    string // 备注前缀，默认 home
	Interval   time.Duration
	Timeout    time.Duration
	LogClear   time.Duration // 自动清空日志的间隔，0 表示不自动清空
	IPv4       bool
	IPv6       bool
	IPv6Prefix int    // IPv6 前缀长度，默认 64
	IPv6Local  bool   // 从本机接口读取 IPv6 前缀（默认），关闭则用外部查询源
	IPv6Iface  string // 读取前缀的接口名，默认 br-lan
	V4Sources  []string
	V6Sources  []string
	APIBase    string
}

func defaultConfig() *Config {
	return &Config{
		Enabled:    true,
		Comment:    "home",
		Interval:   15 * time.Minute,
		Timeout:    10 * time.Second,
		LogClear:   24 * time.Hour,
		IPv4:       true,
		IPv6:       true,
		IPv6Prefix: 64,
		IPv6Local:  true,
		IPv6Iface:  "br-lan",
		V4Sources:  append([]string(nil), defaultV4Providers...),
		V6Sources:  append([]string(nil), defaultV6Providers...),
		APIBase:    "https://api.cloudflare.com/client/v4",
	}
}

// parseUCI 只解析 /etc/config/cf_list 里的 option/list，够用即可（不依赖 libuci）
func parseUCI(path string) (map[string][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	opts := make(map[string][]string)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := splitUCILine(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "option":
			if len(fields) >= 3 {
				opts[fields[1]] = []string{fields[2]}
			}
		case "list":
			if len(fields) >= 3 {
				opts[fields[1]] = append(opts[fields[1]], fields[2])
			}
		}
	}
	return opts, sc.Err()
}

// splitUCILine 按空白切分，支持 'single' "double" 引号
func splitUCILine(line string) []string {
	var (
		out   []string
		cur   strings.Builder
		quote byte
		has   bool
	)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' && i+1 < len(line) {
				i++
				cur.WriteByte(line[i])
			} else {
				cur.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote = c
			has = true
		case c == ' ' || c == '\t':
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteByte(c)
			has = true
		}
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}

func loadConfig(path string) (*Config, error) {
	return loadConfigEx(path, true)
}

// loadConfigEx 在 strict=false 时允许 account_id / list_id / api_token 为空，
// 供 `cf-list ip` 这类只做检测、不访问 Cloudflare 的命令使用。
func loadConfigEx(path string, strict bool) (*Config, error) {
	cfg := defaultConfig()

	opts, err := parseUCI(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("找不到配置文件 %s", path)
		}
		return nil, fmt.Errorf("读取配置失败: %v", err)
	}

	get := func(key string) (string, bool) {
		v, ok := opts[key]
		if !ok || len(v) == 0 {
			return "", false
		}
		return strings.TrimSpace(v[0]), true
	}
	getList := func(key string) []string {
		var out []string
		for _, v := range opts[key] {
			for _, item := range strings.Fields(v) {
				if item != "" {
					out = append(out, item)
				}
			}
		}
		return out
	}
	getBool := func(key string, def bool) bool {
		s, ok := get(key)
		if !ok {
			return def
		}
		switch strings.ToLower(s) {
		case "1", "on", "true", "yes", "enabled":
			return true
		case "0", "off", "false", "no", "disabled":
			return false
		}
		return def
	}
	getInt := func(key string, def int) int {
		s, ok := get(key)
		if !ok {
			return def
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return def
		}
		return n
	}

	cfg.Enabled = getBool("enabled", cfg.Enabled)
	if v, ok := get("account_id"); ok {
		cfg.AccountID = v
	}
	if v, ok := get("list_id"); ok {
		cfg.ListID = v
	}
	if v, ok := get("api_token"); ok {
		cfg.APIToken = v
	}
	if v, ok := get("comment"); ok && v != "" {
		cfg.Comment = v
	}
	cfg.IPv4 = getBool("ipv4", cfg.IPv4)
	cfg.IPv6 = getBool("ipv6", cfg.IPv6)
	cfg.IPv6Local = getBool("ipv6_local", cfg.IPv6Local)
	if v, ok := get("ipv6_interface"); ok && v != "" {
		cfg.IPv6Iface = v
	}

	if n := getInt("interval", int(cfg.Interval/time.Second)); n > 0 {
		cfg.Interval = time.Duration(n) * time.Second
	}
	if n := getInt("timeout", int(cfg.Timeout/time.Second)); n > 0 {
		cfg.Timeout = time.Duration(n) * time.Second
	}
	// 单位是小时；0 表示不自动清空
	if n := getInt("log_clear_interval", int(cfg.LogClear/time.Hour)); n >= 0 && n <= 8760 {
		cfg.LogClear = time.Duration(n) * time.Hour
	}
	if n := getInt("ipv6_prefix", cfg.IPv6Prefix); n > 0 && n <= 128 {
		cfg.IPv6Prefix = n
	}
	if v := getList("ipv4_providers"); len(v) > 0 {
		cfg.V4Sources = v
	}
	if v := getList("ipv6_providers"); len(v) > 0 {
		cfg.V6Sources = v
	}
	if v, ok := get("api_base"); ok && v != "" {
		cfg.APIBase = strings.TrimRight(v, "/")
	}

	if strict {
		if strings.TrimSpace(cfg.AccountID) == "" || strings.TrimSpace(cfg.ListID) == "" || strings.TrimSpace(cfg.APIToken) == "" {
			return nil, fmt.Errorf("配置不完整：请先在 %s 里填写 account_id / list_id / api_token", path)
		}
		if !cfg.IPv4 && !cfg.IPv6 {
			return nil, fmt.Errorf("ipv4 和 ipv6 都被关闭，没有可更新的内容")
		}
	}
	return cfg, nil
}

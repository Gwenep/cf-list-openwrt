package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// progVersion 在打包时由 -ldflags "-X main.progVersion=..." 覆盖，因此必须是 var。
var progVersion = "1.0.1"

func main() {
	fs := flag.NewFlagSet("cf-list", flag.ContinueOnError)
	cfgPath := fs.String("c", defaultConfigPath, "配置文件路径")
	fs.StringVar(cfgPath, "config", defaultConfigPath, "配置文件路径")
	dryRun := fs.Bool("n", false, "只检测并打印结果，不写入 Cloudflare")
	verbose := fs.Bool("v", false, "输出更详细的日志")
	showVer := fs.Bool("V", false, "显示版本号")

	args := os.Args[1:]
	cmd := ""
	rest := make([]string, 0, len(args))
	// 命令可以写在选项前后（cf-list check -c xx 或 cf-list -c xx check），手工扫一遍
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-c" || a == "--c" || a == "-config" || a == "--config":
			rest = append(rest, a)
			if i+1 < len(args) {
				rest = append(rest, args[i+1])
				i++
			}
		case strings.HasPrefix(a, "-c=") || strings.HasPrefix(a, "--c=") ||
			strings.HasPrefix(a, "-config=") || strings.HasPrefix(a, "--config="):
			rest = append(rest, a)
		case cmd == "" && !strings.HasPrefix(a, "-"):
			cmd = a
		default:
			rest = append(rest, a)
		}
	}
	if cmd == "" {
		cmd = "run"
	}
	if err := fs.Parse(rest); err != nil {
		os.Exit(2)
	}
	if *showVer || cmd == "version" {
		fmt.Printf("cf-list %s\n", progVersion)
		return
	}
	if cmd == "help" || cmd == "usage" {
		usage()
		return
	}

	// Go 默认不认 POSIX 时区串（CST-8），这里统一校正成本地时间
	applyTimezone()

	log := newLogger(os.Stderr, *verbose)

	// ip 只是本地诊断，不写入日志文件
	if cmd != "ip" {
		if f, err := openLogFile(); err == nil {
			defer f.Close()
			log = newLogger(io.MultiWriter(os.Stderr, f), *verbose)
		} else {
			log.warnf("无法写入日志文件 %s: %v", logFilePath, err)
		}
	}

	// ip 只做本地出口检测，不需要 Cloudflare 凭据
	cfg, err := loadConfigEx(*cfgPath, cmd != "ip")
	if err != nil {
		log.errorf("%v", err)
		os.Exit(1)
	}

	switch cmd {
	case "ip":
		if err := showLocalIP(cfg, log); err != nil {
			log.errorf("%v", err)
			os.Exit(1)
		}
	case "run", "once", "update":
		if err := runOnce(cfg, *dryRun, log); err != nil {
			log.errorf("更新失败: %v", err)
			os.Exit(1)
		}
	case "check", "test":
		if err := runOnce(cfg, true, log); err != nil {
			log.errorf("检测失败: %v", err)
			os.Exit(1)
		}
	case "daemon":
		if err := runDaemon(cfg, *cfgPath, *dryRun, log); err != nil {
			log.errorf("%v", err)
			os.Exit(1)
		}
	case "version":
		fmt.Printf("cf-list %s\n", progVersion)
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `用法: cf-list [选项] [命令]

命令:
  run       执行一次更新（默认）
  check     只检测并打印将要做的变更，不写入 Cloudflare
  ip        只检测本机出口公网 IP，不访问 Cloudflare（无需凭据）
  daemon    常驻运行，按 interval 定时更新（init.d 使用）
  version   显示版本

选项:
  -c <路径>  配置文件，默认 /etc/config/cf_list
  -n         不写入 Cloudflare（同 check）
  -v         详细日志
  -V         显示版本
`)
}

// ---- 本地出口 IP 检测 ----

// showLocalIP 只探测本机出口 IP，不访问 Cloudflare，用于排查“检测到的地址不对”。
// 结果写 stdout，诊断信息默认丢弃（加 -v 时写 stderr）。
func showLocalIP(cfg *Config, log *logger) error {
	out := log
	if !log.verbose {
		out = newLogger(io.Discard, false)
	}

	probe := *cfg
	probe.IPv4 = true
	probe.IPv6 = true

	ctx, cancel := context.WithTimeout(context.Background(), probe.Timeout*2)
	defer cancel()

	v4, ok4 := detectIPv4(ctx, &probe, out)
	v6, ok6 := detectIPv6(ctx, &probe, out)

	if ok4 {
		fmt.Printf("IPv4 %s\n", v4)
	}
	if ok6 {
		fmt.Printf("IPv6 %s\n", v6)
	}
	if !ok4 && !ok6 {
		return fmt.Errorf("未检测到公网 IP，请检查网络或 ipv4_providers / ipv6_providers 配置")
	}
	return nil
}

// ---- 日志 ----

type logger struct {
	w       io.Writer
	verbose bool
}

func newLogger(w io.Writer, verbose bool) *logger {
	return &logger{w: w, verbose: verbose}
}

func (l *logger) logf(level, format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	fmt.Fprintf(l.w, "%s [%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), level, msg)
}

func (l *logger) infof(format string, a ...any)  { l.logf("INFO", format, a...) }
func (l *logger) warnf(format string, a ...any)  { l.logf("WARN", format, a...) }
func (l *logger) errorf(format string, a ...any) { l.logf("ERROR", format, a...) }
func (l *logger) debugf(format string, a ...any) {
	if l.verbose {
		l.logf("DEBUG", format, a...)
	}
}

// ---- 常驻模式 ----

func runDaemon(cfg *Config, cfgPath string, dryRun bool, log *logger) error {
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	hupCh := make(chan os.Signal, 1)
	signal.Notify(hupCh, syscall.SIGHUP)

	log.infof("cf-list %s 启动，间隔 %s，配置文件 %s", progVersion, cfg.Interval, cfgPath)

	for {
		// 按 log_clear_interval 定期清空日志文件（默认 24 小时）
		maybeClearLog(cfg, log)

		start := time.Now()
		if err := runOnce(cfg, dryRun, log); err != nil {
			log.errorf("本轮更新失败: %v", err)
		}
		wait := cfg.Interval - time.Since(start)
		if wait < 30*time.Second {
			wait = 30 * time.Second
		}
		log.debugf("下一轮在 %s 后执行", wait.Round(time.Second))

		select {
		case s := <-sigCh:
			log.infof("收到信号 %v，退出", s)
			return nil
		case <-hupCh:
			log.infof("收到 SIGHUP，重新加载配置")
			if c, err := loadConfig(cfgPath); err != nil {
				log.errorf("重新加载配置失败，继续使用旧配置: %v", err)
			} else {
				*cfg = *c
				log.infof("配置已重新加载，间隔 %s", cfg.Interval)
			}
			continue // 立即执行一轮
		case <-time.After(wait):
		}
	}
}

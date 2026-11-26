package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	logFilePath  = "/var/log/cf-list.log" // 自己维护的日志（/var 是 tmpfs，不伤闪存）
	logClearMark = "/var/run/cf-list.log.clear"
	logMaxBytes  = 512 * 1024
)

func openLogFile() (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(logFilePath), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

// maybeClearLog 到了设定的间隔（或文件超过上限）就清空日志文件。
// 只在常驻模式调用，手动执行不会突然清空。
func maybeClearLog(cfg *Config, log *logger) {
	now := time.Now()

	if st, err := os.Stat(logFilePath); err == nil && st.Size() > logMaxBytes {
		if err := os.Truncate(logFilePath, 0); err == nil {
			log.infof("日志文件超过 %d KB，已清空", logMaxBytes/1024)
			writeClearMark(now)
		}
		return
	}
	if cfg.LogClear <= 0 {
		return
	}

	// 没有标记文件说明是刚启动/刚安装，先记下时间，等下一个周期再清
	b, err := os.ReadFile(logClearMark)
	if err != nil {
		writeClearMark(now)
		return
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		writeClearMark(now)
		return
	}
	if now.Sub(time.Unix(ts, 0)) < cfg.LogClear {
		return
	}

	if err := os.Truncate(logFilePath, 0); err != nil {
		log.warnf("清空日志失败: %v", err)
		return
	}
	log.infof("已按设置清空日志（间隔 %s）", cfg.LogClear)
	writeClearMark(now)
}

func writeClearMark(t time.Time) {
	if err := os.MkdirAll(filepath.Dir(logClearMark), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(logClearMark, []byte(strconv.FormatInt(t.Unix(), 10)), 0o644)
}

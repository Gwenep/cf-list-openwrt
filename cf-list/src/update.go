package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// runOnce 执行一轮完整流程：检测本机 IP -> 对比列表 -> 只增删有变化的项
func runOnce(cfg *Config, dryRun bool, log *logger) error {
	start := time.Now()
	log.infof("=== 开始检查（account %s... / list %s...）===",
		short(cfg.AccountID), short(cfg.ListID))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	type v4res struct {
		ip string
		ok bool
	}
	type v6res struct {
		ip string
		ok bool
	}
	type itemres struct {
		items []cfItem
		err   error
	}

	v4ch := make(chan v4res, 1)
	v6ch := make(chan v6res, 1)
	itemch := make(chan itemres, 1)

	// 三项互不依赖，并发执行以缩短总耗时
	go func() { ip, ok := detectIPv4(ctx, cfg, log); v4ch <- v4res{ip, ok} }()
	go func() { ip, ok := detectIPv6(ctx, cfg, log); v6ch <- v6res{ip, ok} }()
	go func() {
		items, err := newCFClient(cfg, log).listItems(ctx)
		itemch <- itemres{items, err}
	}()

	v4 := <-v4ch
	v6 := <-v6ch
	items := <-itemch

	if items.err != nil {
		return fmt.Errorf("获取列表现有项失败: %v", items.err)
	}
	if !v4.ok && !v6.ok {
		return fmt.Errorf("IPv4 和 IPv6 都没检测到，本轮不做任何修改")
	}
	log.infof("配置: 备注前缀 %q，IPv4=%v，IPv6=%v，查询超时 %s",
		cfg.Comment, cfg.IPv4, cfg.IPv6, cfg.Timeout)
	log.infof("列表里现有 %d 项", len(items.items))

	// check（dry-run）或 -v 时把列表内容打出来，
	// 这样"没有变化"时能直接看到是本机 IP 与列表项本来就一致，还是根本没匹配上备注
	show := log.verbose || dryRun
	if show {
		for i, it := range items.items {
			if i >= 20 {
				log.infof("  ... 其余 %d 项省略", len(items.items)-20)
				break
			}
			log.infof("  - %s (%s)", it.IP, it.Comment)
		}
	}

	existing := make(map[string]bool, len(items.items))
	for _, it := range items.items {
		existing[strings.TrimSpace(it.IP)] = true
	}

	// 只处理备注前缀匹配的项（默认 home / home-v6），其它项（如 work）保持不动
	var (
		deleteIDs []string
		removed   []string
		matched   int
	)
	for _, it := range items.items {
		comment := strings.TrimSpace(it.Comment)
		if !strings.HasPrefix(comment, cfg.Comment) {
			continue
		}
		matched++
		ip := strings.TrimSpace(it.IP)
		var want, kind string
		if strings.Contains(ip, ":") {
			want, kind = v6.ip, "IPv6" // IPv6 没取到时不清除现有项
		} else {
			want, kind = v4.ip, "IPv4"
		}
		switch {
		case want == "":
			if show {
				log.infof("  保留 %s（%s）：本轮没检测到%s，不删除", ip, comment, kind)
			}
		case want == ip:
			if show {
				log.infof("  保持 %s（%s）：与检测结果一致", ip, comment)
			}
		default:
			if show {
				log.infof("  将移除 %s（%s）：%s 已变为 %s", ip, comment, kind, want)
			}
			deleteIDs = append(deleteIDs, it.ID)
			removed = append(removed, ip)
		}
	}
	if matched == 0 && len(items.items) > 0 {
		log.warnf("列表里没有备注以 %q 开头的项，不会删除任何旧项；请确认 option comment 与列表项备注一致",
			cfg.Comment)
	}

	now := time.Now().Format("2006-01-02 15:04")
	var addItems []cfItem
	if v4.ok {
		if existing[v4.ip] {
			if show {
				log.infof("  %s 已经在列表里，不重复添加", v4.ip)
			}
		} else {
			addItems = append(addItems, cfItem{IP: v4.ip, Comment: fmt.Sprintf("%s %s", cfg.Comment, now)})
		}
	}
	if v6.ok {
		if existing[v6.ip] {
			if show {
				log.infof("  %s 已经在列表里，不重复添加", v6.ip)
			}
		} else {
			addItems = append(addItems, cfItem{IP: v6.ip, Comment: fmt.Sprintf("%s-v6 %s", cfg.Comment, now)})
		}
	}

	if len(deleteIDs) == 0 && len(addItems) == 0 {
		log.infof("IPv4 / IPv6 都没有变化，无需更新（耗时 %s）", time.Since(start).Round(time.Millisecond))
		return nil
	}

	if len(removed) > 0 {
		log.infof("将移除旧项: %s", strings.Join(removed, ", "))
	}
	if len(addItems) > 0 {
		var ips []string
		for _, it := range addItems {
			ips = append(ips, it.IP)
		}
		log.infof("将添加新项: %s", strings.Join(ips, ", "))
	}

	if dryRun {
		log.infof("（dry-run）未写入 Cloudflare")
		return nil
	}

	cf := newCFClient(cfg, log)
	if err := cf.deleteItems(ctx, deleteIDs); err != nil {
		return fmt.Errorf("删除旧项失败: %v", err)
	}
	if err := cf.addItems(ctx, addItems); err != nil {
		return fmt.Errorf("添加新项失败: %v", err)
	}

	for _, it := range addItems {
		log.infof("  ✔ %s (%s)", it.IP, it.Comment)
	}
	log.infof("列表更新完成：删除 %d 项，添加 %d 项（耗时 %s）",
		len(deleteIDs), len(addItems), time.Since(start).Round(time.Millisecond))
	return nil
}

func short(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8]
}

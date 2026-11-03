package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"lockchain-base/internal/config"
	"lockchain-base/internal/events"
	"lockchain-base/internal/plugin"
)

func main() {
	dir := flag.String("dir", ".", "工作目录")
	sim := flag.Bool("sim", false, "跑模拟器剧本")
	live := flag.Bool("live", false, "连接真实 B站（尚未接入）")
	flag.Parse()
	if *dir == "." {
		if _, err := os.Stat("config.json"); err != nil {
			if exe, err := os.Executable(); err == nil {
				if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "config.json")); err == nil {
					*dir = filepath.Dir(exe)
				}
			}
		}
	}

	// 导入命令：base import <zip|dir>
	if flag.NArg() >= 1 && flag.Arg(0) == "import" {
		if flag.NArg() < 2 {
			fmt.Fprintln(os.Stderr, "用法：base import <插件zip或文件夹>")
			os.Exit(2)
		}
		src := flag.Arg(1)
		cfg0, _ := config.Load(filepath.Join(*dir, "config.json"))
		var m plugin.Manifest
		var err error
		if strings.HasSuffix(strings.ToLower(src), ".zip") {
			m, err = plugin.ImportZip(src, resolvePluginsDir(*dir, cfg0.PluginsDir))
		} else {
			m, err = plugin.ImportDir(src, resolvePluginsDir(*dir, cfg0.PluginsDir))
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "导入失败：", err)
			os.Exit(1)
		}
		fmt.Printf("已导入插件 %s %s\n", m.Name, m.Version)
		return
	}

	if *live {
		if os.Getenv("BILI_SESSDATA") == "" {
			fmt.Fprintln(os.Stderr, "缺少 BILI_SESSDATA，已拒绝 --live")
		} else {
			fmt.Fprintln(os.Stderr, "CLI --live 已停用；真实直播连接和二维码登录请使用 Wails GUI")
		}
		os.Exit(2)
	}
	cfgPath := filepath.Join(*dir, "config.json")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		cfg = config.Default(*dir)
	}
	mans, errs := plugin.Discover(resolvePluginsDir(*dir, cfg.PluginsDir), cfg.Enabled)
	for _, e := range errs {
		fmt.Fprintln(os.Stderr, "插件清单错误：", e)
	}
	fmt.Printf("发现插件 %d 个\n", len(mans))
	var runnings []*plugin.Running
	defer func() {
		for _, running := range runnings {
			running.Stop()
		}
	}()
	for _, m := range mans {
		r, err := plugin.Start(m)
		if err != nil {
			fmt.Printf("插件 %s 启动失败（已隔离）：%v\n", m.Name, err)
			continue
		}
		fmt.Printf("插件 %s 已就绪\n", m.Name)
		runnings = append(runnings, r)
	}
	if *sim {
		fmt.Println("模拟器：发送 10 条混合事件")
		for _, e := range simScript() {
			if err := events.Validate(e); err != nil {
				fmt.Fprintln(os.Stderr, "事件校验失败：", err)
				continue
			}
			for _, running := range runnings {
				if subscribes(running.Manifest.Subscribe, e.Kind) {
					_ = running.SendEvent(e)
				}
			}
			fmt.Printf(" -> %s %s %v\n", e.ID, e.Kind, e.Data)
		}
		time.Sleep(1500 * time.Millisecond)
		return
	}
	fmt.Println("运行中，按 Ctrl+C 退出")
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	<-ch
}

func resolvePluginsDir(baseDir, pluginsDir string) string {
	if pluginsDir == "" {
		pluginsDir = "plugins"
	}
	if filepath.IsAbs(pluginsDir) {
		return filepath.Clean(pluginsDir)
	}
	return filepath.Join(baseDir, pluginsDir)
}

func subscribes(items []string, kind string) bool {
	for _, item := range items {
		if item == kind {
			return true
		}
	}
	return false
}

func simScript() []events.Event {
	return []events.Event{
		events.NewSim("danmu", "sim-01", "来了"),
		events.NewSim("gift", "sim-02", "送了小花"),
		events.NewSim("interact", "sim-03", "关注了"),
		events.NewSim("danmu", "sim-04", "哈哈哈"),
		events.NewSim("gift", "sim-05", "送了大啤酒"),
		events.NewSim("guard", "sim-06", "开舰长了"),
		events.NewSim("superchat", "sim-07", "SC 留言"),
		events.NewSim("interact", "sim-08", "分享了"),
		events.NewSim("danmu", "sim-09", "前排"),
		events.NewSim("system", "sim-10", "心跳"),
	}
}

package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"lockchain-base/internal/appdirs"
	"lockchain-base/internal/config"
	"lockchain-base/internal/events"
	"lockchain-base/internal/plugin"
)

// basePluginAPIVersion 必须与桌面端（cmd/gui-wails/app.go 的 pluginAPIVersion）一致。
const basePluginAPIVersion = plugin.CurrentPluginAPIVersion

func main() {
	dir := flag.String("dir", ".", "工作目录")
	sim := flag.Bool("sim", false, "运行模拟触发剧本")
	live := flag.Bool("live", false, "已停用；请使用桌面应用连接 B站")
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
		m, err := importPluginPackage(*dir, src, config.Save)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("已导入插件 %s %s\n", m.Name, m.Version)
		fmt.Println("插件默认停用，请确认来源后在桌面应用中手动启用")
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
	if os.IsNotExist(err) {
		cfg = config.Default()
	} else if err != nil {
		fmt.Fprintln(os.Stderr, "配置加载失败：", err)
		os.Exit(2)
	}
	runPluginsDir := resolvePluginsDir(*dir)
	if isRootDir(runPluginsDir) {
		fmt.Fprintln(os.Stderr, "插件目录不能是文件系统根目录")
		os.Exit(2)
	}
	mans, errs := plugin.Discover(runPluginsDir, cfg.Enabled)
	for _, e := range errs {
		fmt.Fprintln(os.Stderr, "插件信息读取异常：", e)
	}
	// 与桌面端一致：只启动声明当前插件契约版本的插件。
	mans = filterCurrentContract(mans)
	fmt.Printf("发现插件 %d 个\n", len(mans))
	var runnings []*plugin.Running
	defer func() {
		for _, running := range runnings {
			running.Stop()
		}
	}()
	dirs := appdirs.New(*dir)
	for _, m := range mans {
		dataDir := dirs.PluginDataDir(m.Name)
		if err := os.MkdirAll(dataDir, 0700); err != nil {
			fmt.Printf("插件 %s 数据目录创建失败（已隔离）：%v\n", m.Name, err)
			continue
		}
		r, err := plugin.StartWithOptions(m, plugin.Options{
			ExtraEnv: map[string]string{
				"SRELM_PLUGIN_DATA_DIR": dataDir,
			},
		}, nil, nil)
		if err != nil {
			fmt.Printf("插件 %s 启动失败（已隔离）：%v\n", m.Name, err)
			continue
		}
		fmt.Printf("插件 %s 已就绪\n", m.Name)
		runnings = append(runnings, r)
	}
	if *sim {
		fmt.Println("模拟触发：发送 10 条混合事件")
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

func resolvePluginsDir(baseDir string) string {
	return filepath.Join(baseDir, "plugins")
}

type configSaveFunc func(string, config.Config) error

func importPluginPackage(baseDir, src string, saveConfig configSaveFunc) (plugin.Manifest, error) {
	var zero plugin.Manifest
	cfg, loadErr := config.Load(filepath.Join(baseDir, "config.json"))
	if os.IsNotExist(loadErr) {
		cfg = config.Default()
	} else if loadErr != nil {
		return zero, fmt.Errorf("配置加载失败：%w", loadErr)
	}
	pluginsDir := resolvePluginsDir(baseDir)
	if isRootDir(pluginsDir) {
		return zero, fmt.Errorf("插件目录不能是文件系统根目录")
	}

	var manifest plugin.Manifest
	var importErr error
	if strings.HasSuffix(strings.ToLower(src), ".zip") {
		inspectM, ierr := plugin.InspectZipManifest(src)
		if ierr != nil {
			return zero, fmt.Errorf("导入失败：%w", ierr)
		}
		if cerr := plugin.ValidateContract(inspectM, basePluginAPIVersion, events.SchemaVersion); cerr != nil {
			return zero, fmt.Errorf("导入失败：%w", cerr)
		}
		if berr := plugin.ValidateMinBaseVersion(inspectM, plugin.BaseVersion); berr != nil {
			return zero, fmt.Errorf("导入失败：%w", berr)
		}
		manifest, importErr = plugin.ImportZip(src, pluginsDir)
	} else {
		inspectM, ierr := plugin.LoadManifest(filepath.Join(src, "plugin.json"))
		if ierr != nil {
			return zero, fmt.Errorf("导入失败：%w", ierr)
		}
		if cerr := plugin.ValidateContract(inspectM, basePluginAPIVersion, events.SchemaVersion); cerr != nil {
			return zero, fmt.Errorf("导入失败：%w", cerr)
		}
		if berr := plugin.ValidateMinBaseVersion(inspectM, plugin.BaseVersion); berr != nil {
			return zero, fmt.Errorf("导入失败：%w", berr)
		}
		manifest, importErr = plugin.ImportDir(src, pluginsDir)
	}
	if importErr != nil {
		return zero, fmt.Errorf("导入失败：%w", importErr)
	}

	if cfg.Enabled == nil {
		cfg.Enabled = map[string]bool{}
	}
	cfg.Enabled[manifest.Name] = false
	if err := saveConfig(filepath.Join(baseDir, "config.json"), cfg); err != nil {
		installedDir := filepath.Join(pluginsDir, manifest.Name)
		if rollbackErr := os.RemoveAll(installedDir); rollbackErr != nil {
			return manifest, fmt.Errorf(
				"插件导入后无法保存停用状态，且回滚失败（残留目录 %s）：%w；回滚错误：%v",
				installedDir,
				err,
				rollbackErr,
			)
		}
		return manifest, fmt.Errorf("插件导入后无法保存停用状态，已回滚导入：%w", err)
	}
	return manifest, nil
}

// isRootDir 判断是否为文件系统根目录，根目录禁止作为插件目录。
func isRootDir(dir string) bool {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	clean := filepath.Clean(abs)
	vol := filepath.VolumeName(clean)
	rest := clean[len(vol):]
	return rest == "" || rest == string(os.PathSeparator)
}

// filterCurrentContract 与桌面端保持一致：接口版本或最低底座版本不一致的插件不启动。
func filterCurrentContract(mans []plugin.Manifest) []plugin.Manifest {
	current := make([]plugin.Manifest, 0, len(mans))
	for _, m := range mans {
		if err := plugin.ValidateContract(m, basePluginAPIVersion, events.SchemaVersion); err != nil {
			fmt.Fprintln(os.Stderr, "插件已跳过：", err)
			continue
		}
		if err := plugin.ValidateMinBaseVersion(m, plugin.BaseVersion); err != nil {
			fmt.Fprintln(os.Stderr, "插件已跳过：", err)
			continue
		}
		current = append(current, m)
	}
	return current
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

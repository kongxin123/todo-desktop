package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"todo-desktop/internal/tasks"
	"todo-desktop/internal/winui"
)

//go:embed VERSION
var buildVersion string

func main() {
	dir := flag.String("data-dir", "", "本地数据目录（默认为程序同级的 data 目录）")
	show := flag.Bool("show", false, "启动时显示主窗口，而不是直接进入托盘")
	version := flag.Bool("version", false, "显示构建版本后退出")
	flag.Parse()
	if *version {
		fmt.Println(strings.TrimSpace(buildVersion))
		return
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := run(*dir, *show); err != nil {
		winui.ShowStartupError(err)
		os.Exit(1)
	}
}

func run(dir string, show bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	options := winui.LaunchOptions{Executable: exe, ShowWindow: show}
	if dir == "" {
		dir = filepath.Join(filepath.Dir(exe), "data")
		// Only a default launch can import the former default JSON. Custom
		// directories stay isolated, including when used for development.
		oldBase := os.Getenv("LOCALAPPDATA")
		if oldBase == "" {
			oldBase, _ = os.UserConfigDir()
		}
		if oldBase != "" {
			options.LegacyJSON, err = filepath.Abs(filepath.Join(oldBase, "TaskCalendar", tasks.LegacyName))
			if err != nil {
				return err
			}
		}
	} else {
		options.CustomDataDir = true
	}
	options.DataDir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	return winui.Run(options)
}

package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"todo-desktop/internal/i18n"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/winui"
)

//go:embed VERSION
var buildVersion string

func main() {
	dir := flag.String("data-dir", "", "本地数据目录（默认为程序同级的 data 目录）")
	show := flag.Bool("show", false, "启动时显示主窗口（默认已显示；仅登录自启时进入托盘）")
	version := flag.Bool("version", false, "显示构建版本后退出")
	checkPacks := flag.Bool("check-language-packs", false, "离线检查语言包并列出可用语言，不启动桌面界面")
	// Windows can hand the Run value to the program as one quoted argument.
	// Register it so that case cannot end in a usage error before the tray
	// starts.
	flag.Bool("autostart", false, "仅由开机自启使用：登录后进入托盘")
	flag.Parse()
	if *version {
		fmt.Println(strings.TrimSpace(buildVersion))
		return
	}
	if *checkPacks {
		if !checkLanguagePacks(*dir) {
			os.Exit(1)
		}
		return
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := run(*dir, *show); err != nil {
		winui.ShowStartupError(err)
		os.Exit(1)
	}
}

func checkLanguagePacks(dir string) bool {
	if dir == "" {
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return false
		}
		dir = filepath.Join(filepath.Dir(exe), "data")
	}
	packs, problems := i18n.Load(filepath.Join(dir, i18n.DirectoryName))
	for _, pack := range packs.Choices() {
		fmt.Printf("%s\t%s\n", pack.ID(), pack.Name())
	}
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, problem)
	}
	return len(problems) == 0
}

func run(dir string, show bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// A sign-in launch stays in the tray; opening the program shows the window.
	options := winui.LaunchOptions{Executable: exe, ShowWindow: show || !winui.SignedInLaunch(os.Args),
		Version: strings.TrimSpace(buildVersion)}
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

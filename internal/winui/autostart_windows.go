package winui

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	autoStartRegistryKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValue       = "GoTaskCalendar"
)

// This is a Windows user preference, not a portable task database preference.
// The app reads the actual registration and never writes it at launch.
type autoStart struct {
	key, executable, dataDir string
}

func (s autoStart) command() string {
	args := []string{s.executable}
	if s.dataDir != "" {
		args = append(args, "-data-dir", s.dataDir)
	}
	return windows.ComposeCommandLine(args)
}

func (s autoStart) status() (registered, currentPath bool, err error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, s.key, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	defer key.Close()
	value, _, err := key.GetStringValue(autoStartValue)
	if errors.Is(err, registry.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, strings.EqualFold(value, s.command()), nil
}

func (s autoStart) set(enabled bool) error {
	if err := s.write(enabled); err != nil {
		return fmt.Errorf("未能更改开机自启：%w", err)
	}
	return nil
}

func (s autoStart) write(enabled bool) error {
	if enabled {
		command := s.command()
		wide, err := windows.UTF16FromString(command)
		if err != nil {
			return err
		}
		// Windows documents a 260-character command limit for the Run key.
		if len(wide)-1 > 260 {
			return errors.New("启动命令超过 Windows 的长度限制，请缩短程序或数据目录路径")
		}
		key, _, err := registry.CreateKey(registry.CURRENT_USER, s.key, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer key.Close()
		return key.SetStringValue(autoStartValue, command)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, s.key, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(autoStartValue); !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

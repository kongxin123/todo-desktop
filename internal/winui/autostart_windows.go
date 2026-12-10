package winui

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"todo-desktop/internal/i18n"
)

const (
	autoStartRegistryKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValue       = "GoTaskCalendar"
	// This argument is only written by this program's sign-in entry. It keeps
	// the automatic launch in the tray while a normal double-click shows the
	// window. The double dash reserves both forms in the standard flag parser,
	// so Windows passing the Run value unsplit cannot print a usage error and
	// exit before showing the tray icon.
	autoStartArgument = "--autostart"
)

// This is a Windows user preference, not a portable task database preference.
// The app reads the actual registration and writes only its own entry, to
// migrate one left by an earlier release.
type autoStart struct {
	key, executable, dataDir string
}

func (s autoStart) baseCommand() []string {
	args := []string{s.executable}
	if s.dataDir != "" {
		args = append(args, "-data-dir", s.dataDir)
	}
	return args
}

func (s autoStart) command() string {
	return windows.ComposeCommandLine(append(s.baseCommand(), autoStartArgument))
}

// SignedInLaunch reports whether this process was started by the sign-in entry,
// so it should stay in the tray. The switch also accepts the quoted argument
// that os.Args may carry when Windows starts the Run value without splitting it.
func SignedInLaunch(arguments []string) bool {
	for _, argument := range arguments[min(1, len(arguments)):] {
		if argument == autoStartArgument || strings.EqualFold(argument, `"`+autoStartArgument+`"`) {
			return true
		}
	}
	return false
}

func (s autoStart) entry() (value string, registered bool, err error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, s.key, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	defer key.Close()
	value, _, err = key.GetStringValue(autoStartValue)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (s autoStart) status() (registered, currentPath bool, err error) {
	value, registered, err := s.entry()
	if err != nil || !registered {
		return false, false, err
	}
	// An entry written by the earlier tray-only release is still this program's
	// current path; upgrade rewrites it with the tray argument.
	current := strings.EqualFold(value, s.command()) ||
		strings.EqualFold(value, windows.ComposeCommandLine(s.baseCommand()))
	return true, current, nil
}

// upgrade adds the tray argument to a sign-in entry written before it existed.
// Entries for another program or data directory are left alone, and a failure
// must not prevent the program from starting.
func (s autoStart) upgrade() error {
	value, registered, err := s.entry()
	if err != nil || !registered || !strings.EqualFold(value, windows.ComposeCommandLine(s.baseCommand())) {
		return err
	}
	return s.write(true)
}

func (s autoStart) set(enabled bool) error {
	if err := s.write(enabled); err != nil {
		return i18n.Wrap("settings.startup.write_failed", err)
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
			return i18n.Error("settings.startup.path_too_long")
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

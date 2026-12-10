package winui

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestSignInLaunchIsDistinguishedFromOpeningTheProgram(t *testing.T) {
	for _, tt := range []struct {
		arguments []string
		signedIn  bool
	}{
		{[]string{`C:\TaskCalendar.exe`}, false},
		{[]string{`C:\TaskCalendar.exe`, "-data-dir", `D:\数据`}, false},
		{[]string{`C:\TaskCalendar.exe`, "-show"}, false},
		{[]string{`C:\TaskCalendar.exe`, "-data-dir", `D:\数据`, "--autostart"}, true},
		{[]string{`C:\TaskCalendar.exe`, `"--autostart"`}, true},
		{[]string{`C:\TaskCalendar.exe`, "--autostart"}, true},
	} {
		if got := SignedInLaunch(tt.arguments); got != tt.signedIn {
			t.Errorf("SignedInLaunch(%q) = %t, want %t", tt.arguments, got, tt.signedIn)
		}
	}
	if SignedInLaunch(nil) {
		t.Error("a program without arguments must open its window")
	}
}

func TestStartupRegistrationWithoutChangingWindowsRun(t *testing.T) {
	// This temporary key is not used by Windows startup.
	keyPath := fmt.Sprintf(`Software\GoTaskCalendar-SelfTest-%d-%d`, os.Getpid(), time.Now().UnixNano())
	key, existed, err := registry.CreateKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	if existed {
		t.Fatal("temporary registry key unexpectedly exists")
	}
	t.Cleanup(func() {
		if err := registry.DeleteKey(registry.CURRENT_USER, keyPath); err != nil {
			t.Error(err)
		}
	})
	if err := key.SetStringValue("Unrelated", "keep"); err != nil {
		t.Fatal(err)
	}
	s := autoStart{key: keyPath, executable: `C:\测试 App\TaskCalendar.exe`, dataDir: `D:\待办 & 数据\`}
	checkStatus := func(s autoStart, wantRegistered, wantCurrent bool) {
		t.Helper()
		reg, current, err := s.status()
		if err != nil || reg != wantRegistered || current != wantCurrent {
			t.Fatalf("startup status = (%t, %t, %v), want (%t, %t, nil)", reg, current, err, wantRegistered, wantCurrent)
		}
	}
	checkStatus(s, false, false)
	if err := s.set(true); err != nil {
		t.Fatal(err)
	}
	checkStatus(s, true, true)
	line, kind, err := key.GetStringValue(autoStartValue)
	if err != nil || kind != registry.SZ || !strings.HasPrefix(line, `"C:\测试 App\TaskCalendar.exe" `) {
		t.Fatalf("expected a quoted executable in a REG_SZ value, got %q (%v)", line, err)
	}
	args, err := windows.DecomposeCommandLine(line)
	if err != nil || !slices.Equal(args, []string{s.executable, "-data-dir", s.dataDir, autoStartArgument}) {
		t.Fatalf("unexpected startup arguments: %+v (%v)", args, err)
	}
	if !SignedInLaunch(args) {
		t.Fatal("the sign-in entry must be recognized as a signed-in launch")
	}
	s.dataDir = ""
	checkStatus(s, true, false)
	if err := s.set(true); err != nil {
		t.Fatal(err)
	}
	line, _, err = key.GetStringValue(autoStartValue)
	if err != nil || line != `"C:\测试 App\TaskCalendar.exe" --autostart` {
		t.Fatalf("portable launch should pass only the tray argument: %q (%v)", line, err)
	}
	if err := s.set(false); err != nil {
		t.Fatal(err)
	}
	checkStatus(s, false, false)
	if got, _, err := key.GetStringValue("Unrelated"); err != nil || got != "keep" {
		t.Fatal("removing startup registration changed another value")
	}
	s.dataDir = `D:\` + strings.Repeat("x", 270)
	if err := s.set(true); err == nil {
		t.Fatal("accepted a command longer than the Windows Run limit")
	}
	checkStatus(s, false, false)
}

func TestStartupUpgradeAddsTrayArgumentOnlyToOwnEntry(t *testing.T) {
	keyPath := fmt.Sprintf(`Software\GoTaskCalendar-SelfTest-%d-%d`, os.Getpid(), time.Now().UnixNano())
	key, _, err := registry.CreateKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	t.Cleanup(func() {
		if err := registry.DeleteKey(registry.CURRENT_USER, keyPath); err != nil {
			t.Error(err)
		}
	})
	s := autoStart{key: keyPath, executable: `C:\App\TaskCalendar.exe`}
	legacy := windows.ComposeCommandLine(s.baseCommand())
	if err := key.SetStringValue(autoStartValue, legacy); err != nil {
		t.Fatal(err)
	}
	if registered, current, err := s.status(); err != nil || !registered || !current {
		t.Fatalf("legacy entry status = (%t, %t, %v), want a current registration", registered, current, err)
	}
	if err := s.upgrade(); err != nil {
		t.Fatal(err)
	}
	line, _, err := key.GetStringValue(autoStartValue)
	if err != nil || line != windows.ComposeCommandLine(append(s.baseCommand(), autoStartArgument)) {
		t.Fatalf("upgraded entry = %q (%v)", line, err)
	}

	// Read-only key creation is enough here; the entry for another program
	// must survive an upgrade untouched.
	other := autoStart{key: keyPath, executable: `C:\App\Other.exe`}
	if err := other.upgrade(); err != nil {
		t.Fatal(err)
	}
	if got, _, err := key.GetStringValue(autoStartValue); err != nil || got != line {
		t.Fatalf("upgrading another program's entry changed it to %q (%v)", got, err)
	}
}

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
	if err != nil || !slices.Equal(args, []string{s.executable, "-data-dir", s.dataDir}) {
		t.Fatalf("unexpected startup arguments: %+v (%v)", args, err)
	}
	s.dataDir = ""
	checkStatus(s, true, false)
	if err := s.set(true); err != nil {
		t.Fatal(err)
	}
	line, _, err = key.GetStringValue(autoStartValue)
	if err != nil || line != `"C:\测试 App\TaskCalendar.exe"` {
		t.Fatalf("portable launch should not pass a data-dir or show flag: %q (%v)", line, err)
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

//go:build windows

package wx

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestOpenWithDefaultAppUsesShellExecute(t *testing.T) {
	orig := shellExecute
	defer func() { shellExecute = orig }()

	var (
		gotVerb string
		gotFile string
		called  bool
	)
	shellExecute = func(hwnd windows.Handle, verb, file, args, cwd *uint16, showCmd int32) error {
		called = true
		gotVerb = windows.UTF16PtrToString(verb)
		gotFile = windows.UTF16PtrToString(file)
		if hwnd != 0 || args != nil || cwd != nil || showCmd != windows.SW_SHOWNORMAL {
			t.Errorf("unexpected ShellExecute args: hwnd=%v args=%v cwd=%v show=%d", hwnd, args, cwd, showCmd)
		}
		return nil
	}

	path := `C:\Users\tester\Documents\季报 final.pdf`
	if err := OpenWithDefaultApp(path); err != nil {
		t.Fatalf("OpenWithDefaultApp: %v", err)
	}
	if !called {
		t.Fatal("ShellExecute was not called")
	}
	if gotVerb != "open" || gotFile != path {
		t.Fatalf("ShellExecute called with verb=%q file=%q", gotVerb, gotFile)
	}
}

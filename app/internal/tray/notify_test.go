package tray

import (
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestNotifyIconDataMatchesWindows(t *testing.T) {
	if got := unsafe.Sizeof(notifyIconData{}); got != 976 {
		t.Errorf("%d bytes, and NOTIFYICONDATAW is 976", got)
	}
}

func TestPutCutsLongText(t *testing.T) {
	for text, want := range map[string]string{"short": "short", strings.Repeat("a", 30): "aaaaaa…", "ééééééé": "ééééééé", strings.Repeat("😀", 9): "😀😀😀…"} {
		var field [8]uint16
		put(field[:], text)
		if got := windows.UTF16ToString(field[:]); got != want && !(strings.HasSuffix(got, "…") && strings.HasPrefix(want, strings.TrimSuffix(got, "…"))) {
			t.Errorf("%q became %q", text, got)
		}
	}
}

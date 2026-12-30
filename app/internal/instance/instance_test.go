package instance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDataDir(t *testing.T) {
	exeDir := t.TempDir()
	t.Setenv(DataDirVariable, "")
	t.Setenv("APPDATA", `C:\Users\someone\AppData\Roaming`)
	if got, err := DataDir(exeDir); err != nil || got != `C:\Users\someone\AppData\Roaming\SplitSink` {
		t.Errorf("installed: %s %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(exeDir, portableMarker), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := DataDir(exeDir); err != nil || got != filepath.Join(exeDir, "data") {
		t.Errorf("portable: %s %v", got, err)
	}
}

func TestTestBuildsShareNothing(t *testing.T) {
	exeDir := t.TempDir()
	t.Setenv(DataDirVariable, "")
	everyday, _ := DataDir(exeDir)
	title, key := Title(), Key()
	channel = next
	defer func() { channel = "" }()
	dir, err := DataDir(exeDir)
	if err != nil || dir == everyday || Title() == title || Key() == key || ID(dir) == ID(everyday) || IsEveryday() {
		t.Errorf("%s %s %s %v", dir, Title(), Key(), err)
	}
	if got, _ := EverydayDataDir(); got != everyday {
		t.Errorf("the everyday app's is %s, not %s", got, everyday)
	}
}

// The VS Code extension has the same example in its tests.
func TestID(t *testing.T) {
	if got := ID(`C:\Users\Someone\AppData\Roaming\SplitSink\`); got != ID(`c:\users\someone\appdata\roaming\splitsink`) || len(got) != len("split-sink-")+16 {
		t.Error(got)
	}
	t.Log(ID(`C:\Users\Someone\AppData\Roaming\SplitSink`))
}

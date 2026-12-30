package suggest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const mb = 1 << 20

func lookAt(t *testing.T, files map[string]int64, skip, tracked []string) []string {
	t.Helper()
	root := t.TempDir()
	for name, size := range files {
		at := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(at)
		if err == nil {
			err = f.Truncate(size)
			f.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	found, err := Look(t.Context(), root, Rules{
		Large: 100 * mb,
		Skip: func(folders []string) (map[string]bool, error) {
			out := map[string]bool{}
			for _, f := range folders {
				out[f] = slices.Contains(skip, f)
			}
			return out, nil
		},
		Tracked: func(folder string) (int, error) {
			if slices.Contains(tracked, folder) {
				return 3, nil
			}
			return 0, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, s := range found {
		out = append(out, fmt.Sprintf("%s>%s:%s", s.Path, s.To, s.Why))
	}
	return out
}

func TestLook(t *testing.T) {
	for name, tc := range map[string]struct {
		files         map[string]int64
		skip, tracked []string
		want          []string
	}{
		"code only":          {files: map[string]int64{"src/a.go": 100, "src/b/c.go": 9, "README.md": 5}},
		"icons stay in git":  {files: map[string]int64{"src/a.go": 100, "src/icons/a.png": 3000, "src/icons/b.png": 3000}},
		"the highest folder": {files: map[string]int64{"assets/images/a.png": 8 * mb, "assets/video/b/c.mp4": 90 * mb, "assets/list.txt": 9, "script/a.md": 50}, want: []string{"assets>cloud:media"}},
		"not the project itself, even if all is media": {
			files: map[string]int64{"day 1/a.MOV": 50 * mb, "day 2/b.mov": 50 * mb, "c.mov": 50 * mb},
			want:  []string{"day 1>cloud:media", "day 2>cloud:media"},
		},
		"media among code":          {files: map[string]int64{"web/a.ts": 10, "web/b.ts": 10, "web/c.ts": 10, "web/video/intro.mp4": 40 * mb}, want: []string{"web/video>cloud:media"}},
		"one video among much code": {files: map[string]int64{"src/a.ts": 10, "src/b.ts": 10, "src/c.ts": 10, "src/intro.mp4": 40 * mb}},
		"too large for GitHub":      {files: map[string]int64{"data/a.csv": 101 * mb, "data/b.csv": 1}, want: []string{"data>cloud:tooLarge"}},
		"can be made again":         {files: map[string]int64{"Cache/a": 1, "app/node_modules/x/a.png": 50 * mb, "app/a.ts": 4}, want: []string{"Cache>nowhere:madeAgain", "app/node_modules>nowhere:madeAgain"}},
		"left out by .gitignore, or set already": {
			files: map[string]int64{"node_modules/a": 1, "assets/a.mp4": 50 * mb}, skip: []string{"node_modules", "assets"},
		},
		"a dist that is in git": {files: map[string]int64{"dist/a.js": 1}, tracked: []string{"dist"}},
		"a cache inside media": {
			files: map[string]int64{"edit/cache/a": 1, "edit/shots/a.mp4": 50 * mb, "edit/b.mp4": 50 * mb},
			want:  []string{"edit/cache>nowhere:madeAgain", "edit/shots>cloud:media"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := lookAt(t, tc.files, tc.skip, tc.tracked)
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

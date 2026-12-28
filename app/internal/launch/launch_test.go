package launch

import "testing"

func TestParse(t *testing.T) {
	const dir = `C:\work`
	for name, tc := range map[string]struct {
		args []string
		want Intent
	}{
		"nothing":            {nil, Intent{Action: ActionOpen}},
		"tray":               {[]string{"--tray"}, Intent{Action: ActionTray}},
		"sync to":            {[]string{"--sync-to", `D:\My Videos\assets`}, Intent{ActionSyncTo, `D:\My Videos\assets`}},
		"sync now":           {[]string{"--sync-now", `D:\v`}, Intent{ActionSyncNow, `D:\v`}},
		"relative":           {[]string{"--sync-to", "assets"}, Intent{ActionSyncTo, `C:\work\assets`}},
		"drive root":         {[]string{"--sync-to", `D:"`}, Intent{ActionSyncTo, `D:\`}},
		"missing path":       {[]string{"--sync-to"}, Intent{Action: ActionOpen}},
		"unknown":            {[]string{"--nope", "x"}, Intent{Action: ActionOpen}},
		"unicode and spaces": {[]string{"--sync-now", `D:\Présentation été`}, Intent{ActionSyncNow, `D:\Présentation été`}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := Parse(tc.args, dir); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

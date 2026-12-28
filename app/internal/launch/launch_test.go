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
		"sync to":            {[]string{"--sync-to", `D:\My Videos\assets`}, Intent{Action: ActionSyncTo, Path: `D:\My Videos\assets`}},
		"sync now":           {[]string{"--sync-now", `D:\v`}, Intent{Action: ActionSyncNow, Path: `D:\v`}},
		"download":           {[]string{"--download", `D:\v`}, Intent{Action: ActionDownload, Path: `D:\v`}},
		"send to":            {[]string{"--send-to", "cloud:personal", `D:\v\assets`}, Intent{Action: ActionSendTo, Path: `D:\v\assets`, Dest: "cloud:personal"}},
		"send to, no path":   {[]string{"--send-to", "nowhere"}, Intent{Action: ActionOpen}},
		"send to, nothing":   {[]string{"--send-to"}, Intent{Action: ActionOpen}},
		"add project":        {[]string{"--add-project", `D:\v`}, Intent{Action: ActionAddProject, Path: `D:\v`}},
		"relative":           {[]string{"--sync-to", "assets"}, Intent{Action: ActionSyncTo, Path: `C:\work\assets`}},
		"drive root":         {[]string{"--sync-to", `D:"`}, Intent{Action: ActionSyncTo, Path: `D:\`}},
		"missing path":       {[]string{"--sync-to"}, Intent{Action: ActionOpen}},
		"unknown":            {[]string{"--nope", "x"}, Intent{Action: ActionOpen}},
		"unicode and spaces": {[]string{"--sync-now", `D:\Présentation été`}, Intent{Action: ActionSyncNow, Path: `D:\Présentation été`}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := Parse(tc.args, dir); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

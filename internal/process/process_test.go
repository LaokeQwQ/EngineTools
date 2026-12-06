package process

import "testing"

func TestMatchExeInDir(t *testing.T) {
	dir := `C:\Program Files\Engine DJ`
	exeNames := []string{"Engine DJ.exe", "QtWebEngineProcess.exe", "uninstall.exe"}

	cases := []struct {
		name    string
		exePath string
		dir     string
		want    string
		wantOK  bool
	}{
		{
			name:    "exact match inside directory",
			exePath: `C:\Program Files\Engine DJ\Engine DJ.exe`,
			dir:     dir,
			want:    "Engine DJ.exe",
			wantOK:  true,
		},
		{
			name:    "case insensitive match with trailing slash in dir",
			exePath: `c:\program files\engine dj\qtwebengineprocess.exe`,
			dir:     dir + `\`,
			want:    "QtWebEngineProcess.exe",
			wantOK:  true,
		},
		{
			name:    "sibling prefix directory must NOT match",
			exePath: `C:\Program Files\Engine DJ Backup\Engine DJ.exe`,
			dir:     dir,
			wantOK:  false,
		},
		{
			name:    "same basename in unrelated directory must NOT match",
			exePath: `C:\Program Files\OtherApp\QtWebEngineProcess.exe`,
			dir:     dir,
			wantOK:  false,
		},
		{
			name:    "empty exe path must NOT match",
			exePath: "",
			dir:     dir,
			wantOK:  false,
		},
		{
			name:    "unlisted exe in target dir must NOT match",
			exePath: `C:\Program Files\Engine DJ\other.exe`,
			dir:     dir,
			wantOK:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := matchExeInDir(tc.exePath, tc.dir, exeNames)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("matchExeInDir(%q, %q) = (%q, %v), want (%q, %v)", tc.exePath, tc.dir, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestIsSafeSystemRoot(t *testing.T) {
	if !isSafeSystemRoot(t.TempDir()) {
		t.Fatal("expected local temp dir to be accepted as safe SystemRoot")
	}
	for _, bad := range []string{"", "relative", `\\evil\share`, `//evil/share`, `\/evil/share`, `/\evil/share`, `\??\C:\Windows`} {
		if isSafeSystemRoot(bad) {
			t.Errorf("isSafeSystemRoot(%q) = true, want false", bad)
		}
	}
}

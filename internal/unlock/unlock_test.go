package unlock

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDevicePathWithMap(t *testing.T) {
	dosMap := map[string]string{
		"C:": `\Device\HarddiskVolume1`,
		"E:": `\Device\HarddiskVolume10`,
		"F:": `\Device\HarddiskVolume1\MountedSub`,
		"X:": `\??\C:\`,
		"Y:": `\??\C:\ı`,
	}

	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "volume 10 must not collide with volume 1 prefix",
			in:   `\Device\HarddiskVolume10\Engine Library\Database2\m.db`,
			want: `E:\Engine Library\Database2\m.db`,
		},
		{
			name: "volume 1 normal file",
			in:   `\Device\HarddiskVolume1\Windows\System32\ntdll.dll`,
			want: `C:\Windows\System32\ntdll.dll`,
		},
		{
			name: "exact volume match without trailing backslash",
			in:   `\Device\HarddiskVolume1`,
			want: `C:`,
		},
		{
			name: "case insensitive device prefix",
			in:   `\device\harddiskvolume10\Music\track.mp3`,
			want: `E:\Music\track.mp3`,
		},
		{
			name: "unmatched volume 12 must not match volume 1",
			in:   `\Device\HarddiskVolume12\track.mp3`,
			want: "",
		},
		{
			name: "longest prefix wins for nested mount",
			in:   `\Device\HarddiskVolume1\MountedSub\file.bin`,
			want: `F:\file.bin`,
		},
		{
			name: "subst deviceName ending with trailing backslash",
			in:   `\??\C:\Users\dj\track.mp3`,
			want: `X:\Users\dj\track.mp3`,
		},
		{
			name: "non-ASCII U+0131 in dosMap vs ASCII I does not panic",
			in:   `\??\C:\I\track.mp3`,
			want: `Y:\track.mp3`,
		},
		{
			name: "non-ASCII U+0131 exact path shorter in bytes than dosMap key does not panic",
			in:   `\??\C:\I`,
			want: `Y:`,
		},
		{
			name: "empty path",
			in:   "",
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveDevicePathWithMap(tc.in, dosMap); got != tc.want {
				t.Fatalf("resolveDevicePathWithMap(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidateDriveLetter(t *testing.T) {
	valid := map[string]string{
		"e:":   "E:",
		"E:":   "E:",
		" z: ": "Z:",
	}
	for in, want := range valid {
		got, err := ValidateDriveLetter(in)
		if err != nil {
			t.Errorf("ValidateDriveLetter(%q) unexpected error: %v", in, err)
		}
		if got != want {
			t.Errorf("ValidateDriveLetter(%q) = %q, want %q", in, got, want)
		}
	}

	invalid := []string{
		"",
		"E",
		`E:\`,
		`C:\Windows`,
		`\\server\share`,
		"EE:",
		"1:",
		"E:foo",
	}
	for _, in := range invalid {
		if got, err := ValidateDriveLetter(in); err == nil {
			t.Errorf("ValidateDriveLetter(%q) = %q, nil; want error", in, got)
		}
	}
}

func TestIsProtectedProcessName(t *testing.T) {
	protected := []string{
		"Engine DJ.exe",
		"offlineanalyzer.exe",
		"explorer.exe",
		"SVCHOST.EXE",
		"csrss.exe",
		"lsass.exe",
		"wininit.exe",
		"winlogon.exe",
		"smss.exe",
		"services.exe",
		"dwm.exe",
		"System",
		"Registry",
		"",
		".",
	}
	for _, name := range protected {
		if !isProtectedProcessName(name) {
			t.Errorf("expected %q to be protected", name)
		}
	}

	unprotected := []string{
		"vlc.exe",
		"foobar2000.exe",
		"notepad.exe",
	}
	for _, name := range unprotected {
		if isProtectedProcessName(name) {
			t.Errorf("expected %q NOT to be protected", name)
		}
	}
}

func TestDriveHasEngineLibrary(t *testing.T) {
	dir := t.TempDir()
	if DriveHasEngineLibrary(dir) {
		t.Fatal("expected false before creating Engine Library directory")
	}
	if err := os.Mkdir(filepath.Join(dir, "Engine Library"), 0755); err != nil {
		t.Fatal(err)
	}
	if !DriveHasEngineLibrary(dir) {
		t.Fatal("expected true after creating Engine Library directory")
	}
}

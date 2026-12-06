package registry

import (
	"sync"
	"testing"
)

func TestCleanDisplayIconPath(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "plain executable path",
			raw:  `C:\Program Files\Engine DJ\Engine DJ.exe`,
			want: `C:\Program Files\Engine DJ\Engine DJ.exe`,
		},
		{
			name: "quoted path with icon index outside quotes",
			raw:  `"C:\Program Files\Engine DJ\Engine DJ.exe",0`,
			want: `C:\Program Files\Engine DJ\Engine DJ.exe`,
		},
		{
			name: "quoted path with negative icon index",
			raw:  `"C:\Program Files\Engine DJ\Engine DJ.exe",-101`,
			want: `C:\Program Files\Engine DJ\Engine DJ.exe`,
		},
		{
			name: "unquoted path with icon index",
			raw:  `C:\Program Files\Engine DJ\Engine DJ.exe,0`,
			want: `C:\Program Files\Engine DJ\Engine DJ.exe`,
		},
		{
			name: "quoted path with icon index inside quotes",
			raw:  `"C:\Program Files\Engine DJ\Engine DJ.exe,0"`,
			want: `C:\Program Files\Engine DJ\Engine DJ.exe`,
		},
		{
			name: "quoted path without index",
			raw:  `  "C:\Program Files\Engine DJ\Engine DJ.exe"  `,
			want: `C:\Program Files\Engine DJ\Engine DJ.exe`,
		},
		{
			name: "comma inside parent directory name preserved",
			raw:  `C:\Audio,Tools\Engine DJ\Engine DJ.exe,0`,
			want: `C:\Audio,Tools\Engine DJ\Engine DJ.exe`,
		},
		{
			name: "comma inside parent directory name without index preserved",
			raw:  `C:\Audio,Tools\Engine DJ\Engine DJ.exe`,
			want: `C:\Audio,Tools\Engine DJ\Engine DJ.exe`,
		},
		{
			name: "empty and whitespace",
			raw:  "   ",
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cleanDisplayIconPath(tc.raw); got != tc.want {
				t.Fatalf("cleanDisplayIconPath(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestEngineDJVersionConcurrency(t *testing.T) {
	t.Cleanup(func() { setEngineDJVersion("") })

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func(v string) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				setEngineDJVersion(v)
				setEngineDJVersion("")
			}
		}("5.4.0")
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_ = GetEngineDJVersion()
			}
		}()
	}
	wg.Wait()

	setEngineDJVersion("5.4.0")
	if got := GetEngineDJVersion(); got != "5.4.0" {
		t.Fatalf("GetEngineDJVersion() = %q, want %q", got, "5.4.0")
	}
	setEngineDJVersion("")
	if got := GetEngineDJVersion(); got != "" {
		t.Fatalf("GetEngineDJVersion() after clear = %q, want empty", got)
	}
}

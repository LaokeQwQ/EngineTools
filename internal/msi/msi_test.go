package msi

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUnsquishGUID(t *testing.T) {
	cases := []struct {
		name     string
		squished string
		want     string
		wantErr  bool
	}{
		{
			name:     "Microsoft standard example",
			squished: "9040110900063D11C8EF10054038389C",
			want:     "{90110409-6000-11D3-8CFE-0150048383C9}",
		},
		{
			name:     "lowercase hex input normalized to uppercase",
			squished: "10fedcba54329876badcfe1032547698",
			want:     "{ABCDEF01-2345-6789-ABCD-EF0123456789}",
		},
		{
			name:     "surrounding whitespace trimmed",
			squished: "  9040110900063D11C8EF10054038389C \n",
			want:     "{90110409-6000-11D3-8CFE-0150048383C9}",
		},
		{
			name:     "wrong length short",
			squished: "9040110900063D11",
			wantErr:  true,
		},
		{
			name:     "wrong length braced GUID",
			squished: "{90110409-6000-11D3-8CFE-0150048383C9}",
			wantErr:  true,
		},
		{
			name:     "non-hex characters",
			squished: "9040110900063D11C8EF10054038389G",
			wantErr:  true,
		},
		{
			name:     "empty",
			squished: "",
			wantErr:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := UnsquishGUID(tc.squished)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("UnsquishGUID(%q) = %q, nil; want error", tc.squished, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("UnsquishGUID(%q) unexpected error: %v", tc.squished, err)
			}
			if got != tc.want {
				t.Fatalf("UnsquishGUID(%q) = %q, want %q", tc.squished, got, tc.want)
			}
			if _, err := ValidateProductCode(got); err != nil {
				t.Fatalf("UnsquishGUID output %q failed ValidateProductCode: %v", got, err)
			}
		})
	}
}

func TestValidateProductCode(t *testing.T) {
	valid := []string{
		"{90110409-6000-11D3-8CFE-0150048383C9}",
		"  {abcdef01-2345-6789-abcd-ef0123456789} ",
	}
	for _, code := range valid {
		got, err := ValidateProductCode(code)
		if err != nil {
			t.Errorf("ValidateProductCode(%q) unexpected error: %v", code, err)
		}
		if got == "" {
			t.Errorf("ValidateProductCode(%q) returned empty string", code)
		}
	}

	invalid := []string{
		"",
		"ALLPRODUCTS",
		"G",
		"T {90110409-6000-11D3-8CFE-0150048383C9}",
		"9040110900063D11C8EF10054038389C",
		"90110409-6000-11D3-8CFE-0150048383C9",
		"{90110409-6000-11D3-8CFE-0150048383C9} ALLPRODUCTS",
		"{90110409-6000-11D3-8CFE-0150048383CG}",
		"-G",
	}
	for _, code := range invalid {
		if _, err := ValidateProductCode(code); !errors.Is(err, ErrInvalidProductCode) {
			t.Errorf("ValidateProductCode(%q) error = %v, want ErrInvalidProductCode", code, err)
		}
	}
}

func TestIsEngineDJProduct(t *testing.T) {
	if !isEngineDJProduct("Engine DJ 5.4.0", "") {
		t.Error("expected Engine DJ displayName match")
	}
	if !isEngineDJProduct("Driver", "inMusic Brands, Inc.") {
		t.Error("expected inMusic publisher match")
	}
	if !isEngineDJProduct("Denon DJ Prime", "") {
		t.Error("expected Denon DJ match")
	}
	if !isEngineDJProduct("AIR Music Technology Component", "") {
		t.Error("expected AIR Music match")
	}
	if isEngineDJProduct("Microsoft Visual C++ 2022", "Microsoft Corporation") {
		t.Error("unexpected match for Microsoft Visual C++")
	}
	if isEngineDJProduct("", "") {
		t.Error("unexpected match for empty displayName/publisher")
	}
}

func TestIsMissingLocalPackage(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "1234.msi")
	if err := os.WriteFile(existing, []byte("msi"), 0644); err != nil {
		t.Fatal(err)
	}

	if !isMissingLocalPackage("", os.Stat) {
		t.Error("empty LocalPackage should be treated as missing")
	}
	if !isMissingLocalPackage(filepath.Join(dir, "missing.msi"), os.Stat) {
		t.Error("non-existent LocalPackage should be treated as missing")
	}
	if isMissingLocalPackage(existing, os.Stat) {
		t.Error("existing LocalPackage should not be treated as missing")
	}
	permErrStat := func(string) (os.FileInfo, error) { return nil, os.ErrPermission }
	if isMissingLocalPackage(existing, permErrStat) {
		t.Error("permission error should not falsely classify LocalPackage as missing")
	}
}

func TestMsizapSystem32Path(t *testing.T) {
	rejected := []string{
		"",
		"relative/windows",
		`\\evil\share`,
		`//evil/share`,
		`\/evil/share`,
		`/\evil/share`,
		`\??\C:\Windows`,
	}
	for _, root := range rejected {
		if got, err := msizapSystem32Path(root); !errors.Is(err, ErrMSIZapNotFound) {
			t.Errorf("msizapSystem32Path(%q) = (%q, %v), want ErrMSIZapNotFound", root, got, err)
		}
	}

	root := t.TempDir()
	got, err := msizapSystem32Path(root)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := filepath.Join(root, "System32", "msizap.exe")
	if got != want {
		t.Fatalf("msizapSystem32Path(%q) = %q, want %q", root, got, want)
	}
}

package database

import (
	"regexp"
	"testing"
)

func TestEngineDJKeyTables(t *testing.T) {
	expected := []struct {
		key     int
		name    string
		camelot string
		id3     string
	}{
		{0, "C", "8B", "C"},
		{1, "Am", "8A", "Am"},
		{2, "G", "9B", "G"},
		{3, "Em", "9A", "Em"},
		{4, "D", "10B", "D"},
		{5, "Bm", "10A", "Bm"},
		{6, "A", "11B", "A"},
		{7, "F#m", "11A", "F#m"},
		{8, "E", "12B", "E"},
		{9, "Dbm", "12A", "Dbm"},
		{10, "B", "1B", "B"},
		{11, "Abm", "1A", "Abm"},
		{12, "F#", "2B", "F#"},
		{13, "Ebm", "2A", "Ebm"},
		{14, "Db", "3B", "Db"},
		{15, "Bbm", "3A", "Bbm"},
		{16, "Ab", "4B", "Ab"},
		{17, "Fm", "4A", "Fm"},
		{18, "Eb", "5B", "Eb"},
		{19, "Cm", "5A", "Cm"},
		{20, "Bb", "6B", "Bb"},
		{21, "Gm", "6A", "Gm"},
		{22, "F", "7B", "F"},
		{23, "Dm", "7A", "Dm"},
	}

	id3Re := regexp.MustCompile(`^[A-G][#b]?m?$`)
	for _, tc := range expected {
		if got := KeyName(tc.key); got != tc.name {
			t.Errorf("KeyName(%d) = %q, want %q", tc.key, got, tc.name)
		}
		if got := KeyCamelot(tc.key); got != tc.camelot {
			t.Errorf("KeyCamelot(%d) = %q, want %q", tc.key, got, tc.camelot)
		}
		gotID3 := KeyID3(tc.key)
		if gotID3 != tc.id3 {
			t.Errorf("KeyID3(%d) = %q, want %q", tc.key, gotID3, tc.id3)
		}
		if len(gotID3) == 0 || len(gotID3) > 3 {
			t.Errorf("KeyID3(%d) = %q has invalid byte length %d (must be 1..3)", tc.key, gotID3, len(gotID3))
		}
		if !id3Re.MatchString(gotID3) {
			t.Errorf("KeyID3(%d) = %q is not strict ASCII ID3v2 TKEY", tc.key, gotID3)
		}
	}

	for _, invalid := range []int{-100, -1, 24, 25, 999} {
		if got := KeyName(invalid); got != "" {
			t.Errorf("KeyName(%d) = %q, want empty", invalid, got)
		}
		if got := KeyCamelot(invalid); got != "" {
			t.Errorf("KeyCamelot(%d) = %q, want empty", invalid, got)
		}
		if got := KeyID3(invalid); got != "" {
			t.Errorf("KeyID3(%d) = %q, want empty", invalid, got)
		}
	}
}

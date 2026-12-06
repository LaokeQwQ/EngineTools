package database

// KeyName converts an Engine DJ numeric key value (0..23) to its musical key
// name (e.g. 0 → "C", 1 → "Am"). Returns "" for unset (< 0) or out-of-range
// values.
func KeyName(key int) string {
	if key < 0 || key >= len(keyNames) {
		return ""
	}
	return keyNames[key]
}

// KeyCamelot converts an Engine DJ numeric key value (0..23) to Camelot
// notation (e.g. 0 → "8B", 1 → "8A"). Returns "" for unset (< 0) or
// out-of-range values.
func KeyCamelot(key int) string {
	if key < 0 || key >= len(camelotKeys) {
		return ""
	}
	return camelotKeys[key]
}

// KeyID3 converts an Engine DJ numeric key value (0..23) to a strict <=3-char
// ASCII ID3v2 TKEY string using '#' and 'b' (e.g. 7 → "F#m", 15 → "Bbm").
// Returns "" for unset (< 0) or out-of-range values.
func KeyID3(key int) string {
	if key < 0 || key >= len(id3Keys) {
		return ""
	}
	return id3Keys[key]
}

// keyNames maps Engine DJ Track.key (0..23, nullable in SQLite; -1 sentinel
// when NULL) to musical key names in Engine DJ's alternating Circle-of-Fifths
// major/relative-minor order.
var keyNames = []string{
	"C",   // 0  – 8B
	"Am",  // 1  – 8A
	"G",   // 2  – 9B
	"Em",  // 3  – 9A
	"D",   // 4  – 10B
	"Bm",  // 5  – 10A
	"A",   // 6  – 11B
	"F#m", // 7  – 11A
	"E",   // 8  – 12B
	"Dbm", // 9  – 12A
	"B",   // 10 – 1B
	"Abm", // 11 – 1A
	"F#",  // 12 – 2B
	"Ebm", // 13 – 2A
	"Db",  // 14 – 3B
	"Bbm", // 15 – 3A
	"Ab",  // 16 – 4B
	"Fm",  // 17 – 4A
	"Eb",  // 18 – 5B
	"Cm",  // 19 – 5A
	"Bb",  // 20 – 6B
	"Gm",  // 21 – 6A
	"F",   // 22 – 7B
	"Dm",  // 23 – 7A
}

// camelotKeys maps Engine DJ Track.key (0..23) to Camelot wheel notation.
var camelotKeys = []string{
	"8B",  // 0  C
	"8A",  // 1  Am
	"9B",  // 2  G
	"9A",  // 3  Em
	"10B", // 4  D
	"10A", // 5  Bm
	"11B", // 6  A
	"11A", // 7  F#m
	"12B", // 8  E
	"12A", // 9  Dbm
	"1B",  // 10 B
	"1A",  // 11 Abm
	"2B",  // 12 F#
	"2A",  // 13 Ebm
	"3B",  // 14 Db
	"3A",  // 15 Bbm
	"4B",  // 16 Ab
	"4A",  // 17 Fm
	"5B",  // 18 Eb
	"5A",  // 19 Cm
	"6B",  // 20 Bb
	"6A",  // 21 Gm
	"7B",  // 22 F
	"7A",  // 23 Dm
}

// id3Keys maps Engine DJ Track.key (0..23) to strict <=3-char ASCII ID3v2 TKEY
// values (ground keys A-G, halfkeys '#'/'b', minor 'm').
var id3Keys = []string{
	"C",   // 0
	"Am",  // 1
	"G",   // 2
	"Em",  // 3
	"D",   // 4
	"Bm",  // 5
	"A",   // 6
	"F#m", // 7
	"E",   // 8
	"Dbm", // 9
	"B",   // 10
	"Abm", // 11
	"F#",  // 12
	"Ebm", // 13
	"Db",  // 14
	"Bbm", // 15
	"Ab",  // 16
	"Fm",  // 17
	"Eb",  // 18
	"Cm",  // 19
	"Bb",  // 20
	"Gm",  // 21
	"F",   // 22
	"Dm",  // 23
}

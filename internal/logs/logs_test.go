package logs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestGetLogsDirEmptyLocalAppData(t *testing.T) {
	t.Setenv("LOCALAPPDATA", "")
	if got := GetLogsDir(); got != "" {
		t.Fatalf("GetLogsDir() = %q, want empty string", got)
	}
	if _, err := AnalyzeLogs(); err == nil {
		t.Fatal("AnalyzeLogs() expected error when LOCALAPPDATA is unset")
	}
}

func TestNormalizeMessageUTF8TruncationAndPatterns(t *testing.T) {
	in := "Error at 0xDEADBEEF id '0123456789abcdef' on 2026-12-06 15:04:05"
	got := normalizeMessage(in)
	want := "Error at 0x... id '...' on YYYY-MM-DD HH:MM:SS"
	if got != want {
		t.Fatalf("normalizeMessage() = %q, want %q", got, want)
	}

	// Build a 250-rune CJK message (750 bytes) to verify truncation operates on runes, not bytes.
	cjk := strings.Repeat("音轨加载失败", 50) // 300 runes
	truncated := normalizeMessage(cjk)
	if !utf8.ValidString(truncated) {
		t.Fatalf("truncated CJK string is invalid UTF-8: %q", truncated)
	}
	if !strings.HasSuffix(truncated, "...") {
		t.Fatalf("expected '...' suffix on truncated string: %q", truncated)
	}
	trimmed := strings.TrimSuffix(truncated, "...")
	if utf8.RuneCountInString(trimmed) != maxNormalizedRunes {
		t.Fatalf("truncated rune count = %d, want %d", utf8.RuneCountInString(trimmed), maxNormalizedRunes)
	}
}

func TestAnalyzeLogsDirRecent50TailAndCounts(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "EngineDJ_latest.txt")

	var sb strings.Builder
	sb.WriteString("[I] Startup complete [2026-12-06T10:00:00.000Z] [main] [core]\n")
	for i := 1; i <= 75; i++ {
		level := "W"
		if i%2 == 0 {
			level = "E"
		}
		fmt.Fprintf(&sb, "[%s] Entry #%03d addr 0x%x [2026-12-06T10:01:%02d.000Z] [worker] [db]\n",
			level, i, 0x1000+i, i%60)
	}
	if err := os.WriteFile(logPath, []byte(sb.String()), 0644); err != nil {
		t.Fatal(err)
	}

	stats, err := AnalyzeLogsDir(dir)
	if err != nil {
		t.Fatalf("AnalyzeLogsDir failed: %v", err)
	}
	if stats.TotalFiles != 1 || stats.TotalLines != 76 {
		t.Fatalf("unexpected totals: files=%d lines=%d", stats.TotalFiles, stats.TotalLines)
	}
	if stats.InfoCount != 1 || stats.WarningCount != 38 || stats.ErrorCount != 37 {
		t.Fatalf("unexpected level counts: info=%d warn=%d err=%d", stats.InfoCount, stats.WarningCount, stats.ErrorCount)
	}
	if len(stats.RecentEntries) != 50 {
		t.Fatalf("len(RecentEntries) = %d, want 50", len(stats.RecentEntries))
	}
	// Must contain the MOST RECENT 50 entries (#026..#075), NOT oldest (#001..#050).
	if !strings.HasPrefix(stats.RecentEntries[0].Message, "Entry #026 ") {
		t.Fatalf("first recent entry = %q, want Entry #026", stats.RecentEntries[0].Message)
	}
	if !strings.HasPrefix(stats.RecentEntries[49].Message, "Entry #075 ") {
		t.Fatalf("last recent entry = %q, want Entry #075", stats.RecentEntries[49].Message)
	}
}

func TestAnalyzeLogsDirPropagatesScannerError(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "huge.txt")
	// Exceed scannerMaxTokenBytes (4 MiB) on a single line.
	hugeLine := strings.Repeat("A", scannerMaxTokenBytes+128)
	if err := os.WriteFile(logPath, []byte(hugeLine), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := AnalyzeLogsDir(dir); err == nil {
		t.Fatal("expected scanner token-too-long error to be propagated")
	}
}

func TestDailyLogRetentionAndSizeRotation(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)

	oldLog := filepath.Join(dir, "2026-12-01.log")
	oldRotated := filepath.Join(dir, "2026-12-01.1.log")
	keepLog := filepath.Join(dir, "2026-12-10.log")
	unrelated := filepath.Join(dir, "notes.txt")
	for _, p := range []string{oldLog, oldRotated, keepLog, unrelated} {
		if err := os.WriteFile(p, []byte("existing\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	d := New(dir)
	d.RetentionDays = 14
	d.MaxFileBytes = 128

	if _, err := d.Write("app", "first entry of the day", now); err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Logs older than 14 days must be pruned, recent and unrelated files preserved.
	if _, err := os.Stat(oldLog); !os.IsNotExist(err) {
		t.Errorf("expected old daily log to be pruned, err=%v", err)
	}
	if _, err := os.Stat(oldRotated); !os.IsNotExist(err) {
		t.Errorf("expected old rotated daily log to be pruned, err=%v", err)
	}
	if _, err := os.Stat(keepLog); err != nil {
		t.Errorf("expected within-retention log to be kept: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Errorf("expected unrelated file to be untouched: %v", err)
	}

	// Trigger size-capped rotation on same day.
	for i := 0; i < 6; i++ {
		if _, err := d.Write("app", strings.Repeat("X", 100), now.Add(time.Duration(i+1)*time.Second)); err != nil {
			t.Fatalf("Write %d failed: %v", i, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "2026-12-20.1.log")); err != nil {
		t.Fatalf("expected rotated segment 2026-12-20.1.log to exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "2026-12-20.log")); err != nil {
		t.Fatalf("expected active log 2026-12-20.log to exist: %v", err)
	}
}

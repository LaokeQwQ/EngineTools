package logs

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultRetentionDays = 14
	defaultMaxFileBytes  = 10 * 1024 * 1024 // 10 MiB
	maxRotatedPerDay     = 5
	dailyDateLayout      = "2006-01-02"
)

type Daily struct {
	Directory     string
	RetentionDays int
	MaxFileBytes  int64

	mu            sync.Mutex
	lastPrunedDay string
}

func New(directory string) *Daily {
	return &Daily{
		Directory:     directory,
		RetentionDays: defaultRetentionDays,
		MaxFileBytes:  defaultMaxFileBytes,
	}
}

func (d *Daily) retentionDays() int {
	if d.RetentionDays <= 0 {
		return defaultRetentionDays
	}
	return d.RetentionDays
}

func (d *Daily) maxFileBytes() int64 {
	if d.MaxFileBytes <= 0 {
		return defaultMaxFileBytes
	}
	return d.MaxFileBytes
}

func (d *Daily) Write(source, message string, at time.Time) (string, error) {
	if at.IsZero() {
		at = time.Now()
	}
	at = at.Local()
	message = strings.ReplaceAll(strings.ReplaceAll(message, "\r\n", "\n"), "\r", "\n")
	entry := fmt.Sprintf("[%s] [%s] %s", at.Format("2006-01-02 15:04:05.000"), source, strings.ReplaceAll(message, "\n", "\n    "))

	d.mu.Lock()
	defer d.mu.Unlock()

	if err := os.MkdirAll(d.Directory, 0755); err != nil {
		return entry, err
	}

	dayKey := at.Format(dailyDateLayout)
	if d.lastPrunedDay != dayKey {
		d.pruneOldLogsLocked(at)
		d.lastPrunedDay = dayKey
	}

	dayPath := filepath.Join(d.Directory, dayKey+".log")
	d.rotateIfOversizedLocked(dayPath, dayKey)

	f, err := os.OpenFile(dayPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return entry, err
	}
	_, writeErr := f.WriteString(entry + "\n")
	closeErr := f.Close()
	if writeErr != nil {
		return entry, writeErr
	}
	return entry, closeErr
}

func (d *Daily) rotateIfOversizedLocked(dayPath, dayKey string) {
	fi, err := os.Stat(dayPath)
	if err != nil || fi.IsDir() || fi.Size() < d.maxFileBytes() {
		return
	}

	// Shift existing rotated segments (.4 -> .5, ..., .1 -> .2) and drop oldest.
	oldest := filepath.Join(d.Directory, fmt.Sprintf("%s.%d.log", dayKey, maxRotatedPerDay))
	_ = os.Remove(oldest)
	for i := maxRotatedPerDay - 1; i >= 1; i-- {
		src := filepath.Join(d.Directory, fmt.Sprintf("%s.%d.log", dayKey, i))
		dst := filepath.Join(d.Directory, fmt.Sprintf("%s.%d.log", dayKey, i+1))
		_ = os.Rename(src, dst)
	}
	_ = os.Rename(dayPath, filepath.Join(d.Directory, fmt.Sprintf("%s.1.log", dayKey)))
}

func (d *Daily) pruneOldLogsLocked(now time.Time) {
	entries, err := os.ReadDir(d.Directory)
	if err != nil {
		return
	}

	cutoffDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).
		AddDate(0, 0, -(d.retentionDays() - 1))

	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		fileDay, ok := parseDailyLogDate(entry.Name())
		if !ok {
			continue
		}
		if fileDay.Before(cutoffDay) {
			_ = os.Remove(filepath.Join(d.Directory, entry.Name()))
		}
	}
}

// parseDailyLogDate parses "YYYY-MM-DD.log" or rotated "YYYY-MM-DD.<N>.log".
func parseDailyLogDate(name string) (time.Time, bool) {
	if !strings.HasSuffix(name, ".log") {
		return time.Time{}, false
	}
	stem := strings.TrimSuffix(name, ".log")
	datePart := stem
	if len(stem) > len(dailyDateLayout) {
		if stem[len(dailyDateLayout)] != '.' {
			return time.Time{}, false
		}
		segStr := stem[len(dailyDateLayout)+1:]
		if seg, err := strconv.Atoi(segStr); err != nil || seg <= 0 {
			return time.Time{}, false
		}
		datePart = stem[:len(dailyDateLayout)]
	}
	if len(datePart) != len(dailyDateLayout) {
		return time.Time{}, false
	}
	t, err := time.Parse(dailyDateLayout, datePart)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// Framework logs go directly to disk to avoid recursively emitting UI events.
type Framework struct{ Daily *Daily }

func (f *Framework) write(level, message string) {
	if _, err := f.Daily.Write("framework/"+level, message, time.Time{}); err != nil {
		fmt.Fprintln(os.Stderr, "Log write failed:", err)
	}
}
func (f *Framework) Print(m string)   { f.write("INFO", m) }
func (f *Framework) Trace(m string)   { f.write("TRACE", m) }
func (f *Framework) Debug(m string)   { f.write("DEBUG", m) }
func (f *Framework) Info(m string)    { f.write("INFO", m) }
func (f *Framework) Warning(m string) { f.write("WARN", m) }
func (f *Framework) Error(m string)   { f.write("ERROR", m) }
func (f *Framework) Fatal(m string)   { f.write("FATAL", m); os.Exit(1) }

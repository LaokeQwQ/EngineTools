package logs

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type LogLevel string

const (
	LevelInfo    LogLevel = "I"
	LevelWarning LogLevel = "W"
	LevelError   LogLevel = "E"

	maxRecentEntries     = 50
	maxNormalizedRunes   = 200
	maxLogFilesToAnalyze = 5
	scannerInitBufBytes  = 64 * 1024
	scannerMaxTokenBytes = 4 * 1024 * 1024
)

type LogEntry struct {
	Level     LogLevel  `json:"level"`
	Timestamp time.Time `json:"timestamp"`
	Thread    string    `json:"thread"`
	Category  string    `json:"category"`
	Message   string    `json:"message"`
}

type LogStats struct {
	TotalFiles    int            `json:"totalFiles"`
	TotalLines    int            `json:"totalLines"`
	InfoCount     int            `json:"infoCount"`
	WarningCount  int            `json:"warningCount"`
	ErrorCount    int            `json:"errorCount"`
	LatestLog     string         `json:"latestLog"`
	TopWarnings   []MessageCount `json:"topWarnings"`
	TopErrors     []MessageCount `json:"topErrors"`
	RecentEntries []LogEntry     `json:"recentEntries"`
}

type MessageCount struct {
	Message string `json:"message"`
	Count   int    `json:"count"`
}

var (
	logPattern = regexp.MustCompile(`^\[([IWE ])\] (.+?)\s+\[(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z)\] \[([^\]]*)\] \[([^\]]*)\]$`)
	reHexAddr  = regexp.MustCompile(`0x[0-9a-fA-F]+`)
	reHexID    = regexp.MustCompile(`'[0-9a-f]{16}'`)
	reDate     = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	reTime     = regexp.MustCompile(`\d{2}:\d{2}:\d{2}`)
)

// GetLogsDir returns the Engine DJ logs directory under LOCALAPPDATA, or an
// empty string when LOCALAPPDATA is unset.
func GetLogsDir() string {
	local := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if local == "" {
		return ""
	}
	return filepath.Join(local, "AIR Music Technology", "EnginePrime", "Logs")
}

func AnalyzeLogs() (*LogStats, error) {
	logsDir := GetLogsDir()
	if logsDir == "" {
		return nil, fmt.Errorf("LOCALAPPDATA environment variable is not set")
	}
	return AnalyzeLogsDir(logsDir)
}

// AnalyzeLogsDir analyzes the most recent Engine DJ .txt log files inside logsDir.
func AnalyzeLogsDir(logsDir string) (*LogStats, error) {
	if strings.TrimSpace(logsDir) == "" {
		return nil, fmt.Errorf("logs directory path is empty")
	}
	if _, err := os.Stat(logsDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("logs directory not found: %s", logsDir)
	} else if err != nil {
		return nil, fmt.Errorf("failed to stat logs directory: %w", err)
	}

	entries, err := os.ReadDir(logsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read logs directory: %w", err)
	}

	var logFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".txt") {
			logFiles = append(logFiles, filepath.Join(logsDir, entry.Name()))
		}
	}

	if len(logFiles) == 0 {
		return nil, fmt.Errorf("no log files found")
	}

	type fileWithTime struct {
		path    string
		modTime time.Time
	}
	filesWithTime := make([]fileWithTime, 0, len(logFiles))
	for _, lf := range logFiles {
		info, err := os.Stat(lf)
		if err != nil {
			continue
		}
		filesWithTime = append(filesWithTime, fileWithTime{lf, info.ModTime()})
	}
	if len(filesWithTime) == 0 {
		return nil, fmt.Errorf("no readable log files found")
	}

	sort.Slice(filesWithTime, func(i, j int) bool {
		if filesWithTime[i].modTime.Equal(filesWithTime[j].modTime) {
			return filesWithTime[i].path > filesWithTime[j].path
		}
		return filesWithTime[i].modTime.After(filesWithTime[j].modTime)
	})
	logFiles = make([]string, len(filesWithTime))
	for i, ft := range filesWithTime {
		logFiles[i] = ft.path
	}

	stats := &LogStats{
		TotalFiles:    len(logFiles),
		LatestLog:     filepath.Base(logFiles[0]),
		TopWarnings:   []MessageCount{},
		TopErrors:     []MessageCount{},
		RecentEntries: []LogEntry{},
	}

	warningCounts := make(map[string]int)
	errorCounts := make(map[string]int)
	recentRing := newRecentEntryRing(maxRecentEntries)

	limit := maxLogFilesToAnalyze
	if len(logFiles) < limit {
		limit = len(logFiles)
	}

	for i := 0; i < limit; i++ {
		if err := analyzeLogFile(logFiles[i], i == 0, stats, warningCounts, errorCounts, recentRing); err != nil {
			return nil, fmt.Errorf("failed to scan log file %s: %w", filepath.Base(logFiles[i]), err)
		}
	}

	stats.RecentEntries = recentRing.entries()
	stats.TopWarnings = topMessages(warningCounts, 10)
	stats.TopErrors = topMessages(errorCounts, 10)

	return stats, nil
}

type recentEntryRing struct {
	buf   []LogEntry
	next  int
	count int
}

func newRecentEntryRing(capacity int) *recentEntryRing {
	return &recentEntryRing{buf: make([]LogEntry, capacity)}
}

func (r *recentEntryRing) push(e LogEntry) {
	if len(r.buf) == 0 {
		return
	}
	r.buf[r.next] = e
	r.next = (r.next + 1) % len(r.buf)
	if r.count < len(r.buf) {
		r.count++
	}
}

func (r *recentEntryRing) entries() []LogEntry {
	out := make([]LogEntry, 0, r.count)
	if r.count == 0 {
		return out
	}
	start := 0
	if r.count == len(r.buf) {
		start = r.next
	}
	for i := 0; i < r.count; i++ {
		out = append(out, r.buf[(start+i)%len(r.buf)])
	}
	return out
}

func analyzeLogFile(
	path string,
	collectRecent bool,
	stats *LogStats,
	warningCounts map[string]int,
	errorCounts map[string]int,
	recentRing *recentEntryRing,
) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, scannerInitBufBytes), scannerMaxTokenBytes)
	for scanner.Scan() {
		line := scanner.Text()
		stats.TotalLines++

		entry := parseLine(line)
		if entry == nil {
			continue
		}

		switch entry.Level {
		case LevelInfo:
			stats.InfoCount++
		case LevelWarning:
			stats.WarningCount++
			warningCounts[normalizeMessage(entry.Message)]++
		case LevelError:
			stats.ErrorCount++
			errorCounts[normalizeMessage(entry.Message)]++
		}

		if collectRecent && (entry.Level == LevelWarning || entry.Level == LevelError) {
			recentRing.push(*entry)
		}
	}
	return scanner.Err()
}

func parseLine(line string) *LogEntry {
	matches := logPattern.FindStringSubmatch(line)
	if matches == nil || len(matches) < 6 {
		return nil
	}

	timestamp, err := time.Parse(time.RFC3339, matches[3])
	if err != nil {
		return nil
	}

	return &LogEntry{
		Level:     LogLevel(strings.TrimSpace(matches[1])),
		Message:   strings.TrimSpace(matches[2]),
		Timestamp: timestamp,
		Thread:    strings.TrimSpace(matches[4]),
		Category:  strings.TrimSpace(matches[5]),
	}
}

func normalizeMessage(msg string) string {
	msg = strings.TrimSpace(msg)

	msg = reHexAddr.ReplaceAllString(msg, "0x...")
	msg = reHexID.ReplaceAllString(msg, "'...'")
	msg = reDate.ReplaceAllString(msg, "YYYY-MM-DD")
	msg = reTime.ReplaceAllString(msg, "HH:MM:SS")

	runes := []rune(msg)
	if len(runes) > maxNormalizedRunes {
		msg = string(runes[:maxNormalizedRunes]) + "..."
	}

	return msg
}

func topMessages(counts map[string]int, limit int) []MessageCount {
	messages := make([]MessageCount, 0, len(counts))
	for msg, count := range counts {
		messages = append(messages, MessageCount{
			Message: msg,
			Count:   count,
		})
	}

	sort.Slice(messages, func(i, j int) bool {
		if messages[i].Count == messages[j].Count {
			return messages[i].Message < messages[j].Message
		}
		return messages[i].Count > messages[j].Count
	})

	if len(messages) > limit {
		messages = messages[:limit]
	}

	return messages
}

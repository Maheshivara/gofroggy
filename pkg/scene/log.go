package scene

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// logger writes timestamped lines to stderr and, when a path is given, to a
// file that starts empty on every run and is synced after every line: the device has no terminal and can be
// switched off at any moment.
type logger struct {
	mu   sync.Mutex
	file *os.File
}

func newLogger(path string) (*logger, error) {
	l := &logger{}
	if path == "" {
		return l, nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return l, fmt.Errorf("open log %s: %w", path, err)
	}
	l.file = f
	return l, nil
}

func (l *logger) logf(format string, args ...any) {
	line := time.Now().Format("15:04:05.000 ") + fmt.Sprintf(format, args...) + "\n"

	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprint(os.Stderr, line)
	if l.file != nil {
		_, _ = l.file.WriteString(line)
		_ = l.file.Sync()
	}
}

func (l *logger) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

package support

import (
	"log/slog"
	"strings"
	"sync"
)

// Log keeps what the service logs. A test may read it at any time.
type Log struct {
	mu   sync.Mutex
	text strings.Builder
}

// Logger returns a logger that writes JSON lines to the log.
func (l *Log) Logger() *slog.Logger { return slog.New(slog.NewJSONHandler(l, nil)) }

func (l *Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *Log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

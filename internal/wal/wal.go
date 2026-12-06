// Package wal implements the append-only log ("write-ahead log") that makes
// the store durable. Every mutation is written as one line at the end of the
// file and fsynced before the command returns, so a crash or kill never loses
// an acknowledged write. On startup the log is replayed from the beginning to
// rebuild the in-memory index.
package wal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"kvstore/internal/protocol"
)

// Log is an append-only file of records. A record is a list of string tokens
// such as ["SET", "name", "alice"].
type Log struct {
	f *os.File
}

// Open opens (creating if needed) the log file at path for appending.
func Open(path string) (*Log, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	return &Log{f: f}, nil
}

// Replay reads every record from the start of the log and passes it to fn.
// A malformed final line (for example a write torn by a crash) is ignored;
// a malformed line in the middle of the file is reported as an error.
func (l *Log) Replay(fn func(rec []string) error) error {
	if _, err := l.f.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("seek log: %w", err)
	}
	r := bufio.NewReader(l.f)
	lineNo := 0
	for {
		line, readErr := r.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return fmt.Errorf("read log: %w", readErr)
		}
		atEOF := errors.Is(readErr, io.EOF)
		lineNo++

		if strings.TrimSpace(line) != "" {
			rec, err := protocol.Split(line)
			// A line without its trailing newline at EOF was never fully
			// written; skip it whether or not it happens to parse.
			if atEOF && !strings.HasSuffix(line, "\n") {
				return nil
			}
			if err != nil {
				return fmt.Errorf("log line %d: %w", lineNo, err)
			}
			if err := fn(rec); err != nil {
				return fmt.Errorf("log line %d: %w", lineNo, err)
			}
		}
		if atEOF {
			return nil
		}
	}
}

// Append writes the records to the end of the log in a single write and
// flushes them to stable storage before returning.
func (l *Log) Append(recs ...[]string) error {
	if len(recs) == 0 {
		return nil
	}
	var b strings.Builder
	for _, rec := range recs {
		b.WriteString(protocol.Join(rec))
		b.WriteByte('\n')
	}
	if _, err := l.f.WriteString(b.String()); err != nil {
		return fmt.Errorf("append log: %w", err)
	}
	if err := l.f.Sync(); err != nil {
		return fmt.Errorf("sync log: %w", err)
	}
	return nil
}

// Close closes the underlying file.
func (l *Log) Close() error {
	return l.f.Close()
}

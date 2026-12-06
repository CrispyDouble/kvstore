package wal

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func readAll(t *testing.T, l *Log) [][]string {
	t.Helper()
	var got [][]string
	if err := l.Replay(func(r []string) error { got = append(got, r); return nil }); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAppendAndReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.db")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	recs := [][]string{{"SET", "a", "1"}, {"SET", "b", "two words"}}
	if err := l.Append(recs...); err != nil {
		t.Fatal(err)
	}
	if err := l.Append([]string{"DEL", "a"}); err != nil {
		t.Fatal(err)
	}
	_ = l.Close()

	l, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	want := [][]string{{"SET", "a", "1"}, {"SET", "b", "two words"}, {"DEL", "a"}}
	if got := readAll(t, l); !reflect.DeepEqual(got, want) {
		t.Fatalf("replay = %q, want %q", got, want)
	}
}

func TestTornFinalLineIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.db")
	content := "\"SET\" \"a\" \"1\"\n\"SET\" \"b\" \"2" // second record cut short
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	want := [][]string{{"SET", "a", "1"}}
	if got := readAll(t, l); !reflect.DeepEqual(got, want) {
		t.Fatalf("replay = %q, want %q", got, want)
	}
}

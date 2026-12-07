package db

import (
	"errors"
	"path/filepath"
	"testing"

	"kvstore/internal/store"
)

func open(t *testing.T, path string) *DB {
	t.Helper()
	d, err := Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Close the log when the test ends. Windows cannot delete the temporary
	// directory while data.db is still open.
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func get(t *testing.T, d *DB, key string) (string, bool) {
	t.Helper()
	v, ok, err := d.Get(key)
	if err != nil {
		t.Fatal(err)
	}
	return v, ok
}

func TestPersistenceAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.db")
	d := open(t, path)
	for _, rec := range [][]string{
		{store.OpSet, "a", "1"},
		{store.OpSet, "a", "2"},
		{store.OpSet, "b", "x"},
		{store.OpDel, "b"},
		{store.OpRPush, "l", "item"},
	} {
		if err := d.Write(rec); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate a crash: no Close, just reopen the file.
	d2 := open(t, path)
	if v, ok := get(t, d2, "a"); !ok || v != "2" {
		t.Fatalf("a = %q, %v; want 2 (last write wins)", v, ok)
	}
	if _, ok := get(t, d2, "b"); ok {
		t.Fatal("deleted key came back after restart")
	}
	if n, _ := d2.LLen("l"); n != 1 {
		t.Fatalf("list length = %d, want 1", n)
	}
}

func TestTransactionAbort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.db")
	d := open(t, path)
	if err := d.Write([]string{store.OpSet, "k", "before"}); err != nil {
		t.Fatal(err)
	}
	if err := d.Begin(); err != nil {
		t.Fatal(err)
	}
	if err := d.Write([]string{store.OpSet, "k", "inside"}); err != nil {
		t.Fatal(err)
	}
	if v, _ := get(t, d, "k"); v != "inside" {
		t.Fatal("transaction should read its own writes")
	}
	if err := d.Abort(); err != nil {
		t.Fatal(err)
	}
	if v, _ := get(t, d, "k"); v != "before" {
		t.Fatalf("after ABORT k = %q, want before", v)
	}
	if v, _ := get(t, open(t, path), "k"); v != "before" {
		t.Fatal("aborted write reached the disk")
	}
}

func TestTransactionCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.db")
	d := open(t, path)
	if err := d.Begin(); err != nil {
		t.Fatal(err)
	}
	if err := d.Write([]string{store.OpSet, "k", "v"}); err != nil {
		t.Fatal(err)
	}
	// Not on disk until COMMIT.
	if _, ok := get(t, open(t, path), "k"); ok {
		t.Fatal("uncommitted write reached the disk")
	}
	if err := d.Commit(); err != nil {
		t.Fatal(err)
	}
	if v, _ := get(t, open(t, path), "k"); v != "v" {
		t.Fatal("committed write was not persisted")
	}
}

func TestTransactionErrors(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "data.db"))
	if !errors.Is(d.Commit(), ErrNoTxnActive) || !errors.Is(d.Abort(), ErrNoTxnActive) {
		t.Fatal("COMMIT/ABORT without BEGIN should fail")
	}
	_ = d.Begin()
	if !errors.Is(d.Begin(), ErrTxnActive) {
		t.Fatal("nested BEGIN should fail")
	}
}

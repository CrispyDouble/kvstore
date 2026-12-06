// Package db ties the in-memory store to the append-only log and adds
// transactions.
//
// Every write follows the same path: the command is turned into one or more
// log records, the records are applied to the in-memory store, and then they
// are appended (and fsynced) to the log. Inside a transaction the records are
// applied in memory immediately (so the transaction can read its own writes)
// but are only written to disk on COMMIT; ABORT restores a snapshot taken at
// BEGIN.
package db

import (
	"errors"
	"fmt"
	"time"

	"kvstore/internal/store"
	"kvstore/internal/wal"
)

// Transaction errors.
var (
	ErrTxnActive   = errors.New("ERR transaction already in progress")
	ErrNoTxnActive = errors.New("ERR no transaction in progress")
)

// DB is a durable key-value database.
type DB struct {
	*store.Store // reads are served straight from the in-memory store

	log *wal.Log

	// Transaction state. snapshot is non-nil while a transaction is open.
	snapshot *store.Store
	pending  [][]string
}

// Open opens the database stored in the log file at path, replaying the log
// to rebuild the in-memory index. now is the clock (time.Now if nil).
func Open(path string, now func() time.Time) (*DB, error) {
	l, err := wal.Open(path)
	if err != nil {
		return nil, err
	}
	s := store.New(now)
	if err := l.Replay(s.Apply); err != nil {
		_ = l.Close()
		return nil, fmt.Errorf("replay %s: %w", path, err)
	}
	return &DB{Store: s, log: l}, nil
}

// Close discards any open transaction and closes the log.
func (d *DB) Close() error {
	if d.InTxn() {
		_ = d.Abort()
	}
	return d.log.Close()
}

// Write applies records to the store and persists them. Inside a transaction
// persistence is deferred until Commit.
func (d *DB) Write(recs ...[]string) error {
	for _, r := range recs {
		if err := d.Store.Apply(r); err != nil {
			return err
		}
	}
	if d.InTxn() {
		d.pending = append(d.pending, recs...)
		return nil
	}
	return d.log.Append(recs...)
}

// InTxn reports whether a transaction is open.
func (d *DB) InTxn() bool {
	return d.snapshot != nil
}

// Begin opens a transaction.
func (d *DB) Begin() error {
	if d.InTxn() {
		return ErrTxnActive
	}
	d.snapshot = d.Store.Clone()
	d.pending = nil
	return nil
}

// Commit writes all of the transaction's records to the log in one append.
func (d *DB) Commit() error {
	if !d.InTxn() {
		return ErrNoTxnActive
	}
	recs := d.pending
	d.snapshot, d.pending = nil, nil
	return d.log.Append(recs...)
}

// Abort discards the transaction and restores the state from before Begin.
func (d *DB) Abort() error {
	if !d.InTxn() {
		return ErrNoTxnActive
	}
	d.Store = d.snapshot
	d.snapshot, d.pending = nil, nil
	return nil
}

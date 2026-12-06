// Package store holds the in-memory state of the database: an index from key
// to entry, where an entry is a string, a hash or a list, plus an optional
// expiry time.
//
// All mutations go through Apply, which takes a log record (for example
// ["SET", "k", "v"]). Live commands and log replay therefore share exactly the
// same code path, which guarantees that replaying the log rebuilds the same
// state the program had before it stopped.
package store

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"kvstore/internal/index"
)

// Record operations written to the log and understood by Apply.
const (
	OpSet        = "SET"        // SET key value          (clears any TTL)
	OpSetKeepTTL = "SETKEEPTTL" // SETKEEPTTL key value   (keeps the TTL; used by INCR/DECR)
	OpDel        = "DEL"        // DEL key
	OpExpireAt   = "EXPIREAT"   // EXPIREAT key unix-milliseconds
	OpFlush      = "FLUSHDB"    // FLUSHDB
	OpHSet       = "HSET"       // HSET key field value
	OpLPush      = "LPUSH"      // LPUSH key value
	OpRPush      = "RPUSH"      // RPUSH key value
	OpLPop       = "LPOP"       // LPOP key
	OpRPop       = "RPOP"       // RPOP key
)

// ErrWrongType is returned when a command is used on a key holding another
// kind of value (for example HGET on a string).
var ErrWrongType = errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")

// Kind identifies the type of value stored in an entry.
type Kind int

// The supported value kinds.
const (
	KindString Kind = iota
	KindHash
	KindList
)

// Entry is the value stored under one key.
type Entry struct {
	Kind     Kind
	Str      string               // KindString
	Hash     *index.Index[string] // KindHash: field -> value
	List     []string             // KindList
	ExpireAt int64                // Unix milliseconds; 0 means no expiry
}

// clone returns a deep copy of the entry.
func (e *Entry) clone() *Entry {
	c := *e
	if e.Hash != nil {
		c.Hash = e.Hash.Clone(func(s string) string { return s })
	}
	if e.List != nil {
		c.List = append([]string(nil), e.List...)
	}
	return &c
}

// Store is the in-memory database.
type Store struct {
	data *index.Index[*Entry]
	now  func() time.Time
}

// New returns an empty store that uses the given clock (time.Now if nil).
func New(now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{data: index.New[*Entry](), now: now}
}

// Clone returns a deep copy of the store, used to roll back transactions.
func (s *Store) Clone() *Store {
	return &Store{data: s.data.Clone((*Entry).clone), now: s.now}
}

// NowMillis returns the store's current time in Unix milliseconds.
func (s *Store) NowMillis() int64 {
	return s.now().UnixMilli()
}

// lookup returns the live entry for key. Expired entries are removed lazily
// here, the first time they are looked at after their deadline.
func (s *Store) lookup(key string) (*Entry, bool) {
	e, ok := s.data.Get(key)
	if !ok {
		return nil, false
	}
	if e.ExpireAt != 0 && s.NowMillis() >= e.ExpireAt {
		s.data.Delete(key)
		return nil, false
	}
	return e, true
}

// lookupKind returns the entry for key if it exists and has the given kind.
// It returns ErrWrongType if the key holds a different kind of value.
func (s *Store) lookupKind(key string, kind Kind) (*Entry, bool, error) {
	e, ok := s.lookup(key)
	if !ok {
		return nil, false, nil
	}
	if e.Kind != kind {
		return nil, false, ErrWrongType
	}
	return e, true, nil
}

// ---------------------------------------------------------------------------
// Mutations
// ---------------------------------------------------------------------------

// Apply executes one log record against the store.
func (s *Store) Apply(rec []string) error {
	if len(rec) == 0 {
		return errors.New("empty record")
	}
	op, args := rec[0], rec[1:]
	want := recordArity(op)
	if want < 0 {
		return fmt.Errorf("unknown record %q", op)
	}
	if len(args) != want {
		return fmt.Errorf("record %s: want %d args, got %d", op, want, len(args))
	}

	switch op {
	case OpSet:
		s.data.Set(args[0], &Entry{Kind: KindString, Str: args[1]})
	case OpSetKeepTTL:
		var ttl int64
		if e, ok := s.lookup(args[0]); ok {
			ttl = e.ExpireAt
		}
		s.data.Set(args[0], &Entry{Kind: KindString, Str: args[1], ExpireAt: ttl})
	case OpDel:
		s.data.Delete(args[0])
	case OpExpireAt:
		ms, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return fmt.Errorf("record EXPIREAT: %w", err)
		}
		if e, ok := s.lookup(args[0]); ok {
			e.ExpireAt = ms
		}
	case OpFlush:
		s.data.Clear()
	case OpHSet:
		return s.applyHSet(args[0], args[1], args[2])
	case OpLPush, OpRPush:
		return s.applyPush(args[0], args[1], op == OpLPush)
	case OpLPop, OpRPop:
		_, _, err := s.applyPop(args[0], op == OpLPop)
		return err
	}
	return nil
}

// recordArity returns the number of arguments a record op takes, or -1 if the
// op is unknown.
func recordArity(op string) int {
	switch op {
	case OpFlush:
		return 0
	case OpDel, OpLPop, OpRPop:
		return 1
	case OpSet, OpSetKeepTTL, OpExpireAt, OpLPush, OpRPush:
		return 2
	case OpHSet:
		return 3
	default:
		return -1
	}
}

func (s *Store) applyHSet(key, field, val string) error {
	e, ok, err := s.lookupKind(key, KindHash)
	if err != nil {
		return err
	}
	if !ok {
		e = &Entry{Kind: KindHash, Hash: index.New[string]()}
		s.data.Set(key, e)
	}
	e.Hash.Set(field, val)
	return nil
}

func (s *Store) applyPush(key, val string, left bool) error {
	e, ok, err := s.lookupKind(key, KindList)
	if err != nil {
		return err
	}
	if !ok {
		e = &Entry{Kind: KindList}
		s.data.Set(key, e)
	}
	if left {
		e.List = append([]string{val}, e.List...)
	} else {
		e.List = append(e.List, val)
	}
	return nil
}

func (s *Store) applyPop(key string, left bool) (string, bool, error) {
	e, ok, err := s.lookupKind(key, KindList)
	if err != nil || !ok || len(e.List) == 0 {
		return "", false, err
	}
	var v string
	if left {
		v, e.List = e.List[0], e.List[1:]
	} else {
		v, e.List = e.List[len(e.List)-1], e.List[:len(e.List)-1]
	}
	if len(e.List) == 0 {
		s.data.Delete(key) // an empty list does not exist, as in Redis
	}
	return v, true, nil
}

// ---------------------------------------------------------------------------
// Reads
// ---------------------------------------------------------------------------

// Get returns the string value stored at key.
func (s *Store) Get(key string) (string, bool, error) {
	e, ok, err := s.lookupKind(key, KindString)
	if err != nil || !ok {
		return "", false, err
	}
	return e.Str, true, nil
}

// Exists reports whether key holds a live (non-expired) value of any kind.
func (s *Store) Exists(key string) bool {
	_, ok := s.lookup(key)
	return ok
}

// TTL returns the remaining time to live of key in milliseconds,
// -1 if the key has no expiry and -2 if it does not exist.
func (s *Store) TTL(key string) int64 {
	e, ok := s.lookup(key)
	switch {
	case !ok:
		return -2
	case e.ExpireAt == 0:
		return -1
	default:
		return e.ExpireAt - s.NowMillis()
	}
}

// Keys returns the live keys k with start <= k <= end in lexicographic order.
// An empty bound is open.
func (s *Store) Keys(start, end string) []string {
	var keys, expired []string
	now := s.NowMillis()
	s.data.Range(start, end, func(k string, e *Entry) bool {
		if e.ExpireAt != 0 && now >= e.ExpireAt {
			expired = append(expired, k)
		} else {
			keys = append(keys, k)
		}
		return true
	})
	for _, k := range expired {
		s.data.Delete(k)
	}
	return keys
}

// HGet returns one field of the hash stored at key.
func (s *Store) HGet(key, field string) (string, bool, error) {
	e, ok, err := s.lookupKind(key, KindHash)
	if err != nil || !ok {
		return "", false, err
	}
	v, ok := e.Hash.Get(field)
	return v, ok, nil
}

// HGetAll returns the fields and values of the hash stored at key as a flat
// list: field1, value1, field2, value2, ... in field order.
func (s *Store) HGetAll(key string) ([]string, error) {
	e, ok, err := s.lookupKind(key, KindHash)
	if err != nil || !ok {
		return nil, err
	}
	out := make([]string, 0, 2*e.Hash.Len())
	e.Hash.Each(func(f, v string) bool {
		out = append(out, f, v)
		return true
	})
	return out, nil
}

// LLen returns the length of the list stored at key.
func (s *Store) LLen(key string) (int, error) {
	e, ok, err := s.lookupKind(key, KindList)
	if err != nil || !ok {
		return 0, err
	}
	return len(e.List), nil
}

// LRange returns the elements of the list at key between start and stop,
// inclusive. Negative indexes count from the end (-1 is the last element).
func (s *Store) LRange(key string, start, stop int) ([]string, error) {
	e, ok, err := s.lookupKind(key, KindList)
	if err != nil || !ok {
		return nil, err
	}
	n := len(e.List)
	if start < 0 {
		start += n
	}
	if stop < 0 {
		stop += n
	}
	if start < 0 {
		start = 0
	}
	if stop >= n {
		stop = n - 1
	}
	if start > stop {
		return nil, nil
	}
	return append([]string(nil), e.List[start:stop+1]...), nil
}

// HFieldExists reports whether field is set in the hash at key.
func (s *Store) HFieldExists(key, field string) (bool, error) {
	_, ok, err := s.HGet(key, field)
	return ok, err
}

// Peek returns the element LPOP (left) or RPOP would remove, without removing it.
func (s *Store) Peek(key string, left bool) (string, bool, error) {
	e, ok, err := s.lookupKind(key, KindList)
	if err != nil || !ok || len(e.List) == 0 {
		return "", false, err
	}
	if left {
		return e.List[0], true, nil
	}
	return e.List[len(e.List)-1], true, nil
}

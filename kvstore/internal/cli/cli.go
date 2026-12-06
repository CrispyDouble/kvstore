// Package cli implements the command-line interface: it reads one command per
// line, executes it against the database and prints the reply.
//
// Reply conventions (kept simple so the output is easy to test):
//   - Successful writes print "OK" or an integer.
//   - A missing value (nil) prints an empty line.
//   - Multi-value replies print one value per line; RANGE ends with "END".
//   - Errors print a line starting with "ERR" (or "WRONGTYPE").
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"kvstore/internal/db"
	"kvstore/internal/protocol"
	"kvstore/internal/store"
)

// errExit is returned by Execute when the user asks to quit.
var errExit = errors.New("exit")

// Session executes commands against one database.
type Session struct {
	db *db.DB
}

// NewSession returns a session bound to d.
func NewSession(d *db.DB) *Session {
	return &Session{db: d}
}

// Run reads commands from r until EOF or EXIT and writes replies to w.
// If prompt is non-empty it is printed before each command (interactive use).
func (s *Session) Run(r io.Reader, w io.Writer, prompt string) error {
	in := bufio.NewScanner(r)
	in.Buffer(make([]byte, 64*1024), 16*1024*1024) // allow long values
	out := bufio.NewWriter(w)

	for {
		if prompt != "" {
			_, _ = out.WriteString(prompt)
			_ = out.Flush()
		}
		if !in.Scan() {
			break
		}
		lines, err := s.ExecuteLine(in.Text())
		if errors.Is(err, errExit) {
			return out.Flush()
		}
		for _, l := range lines {
			_, _ = out.WriteString(l)
			_ = out.WriteByte('\n')
		}
		// Flush after every command so each reply is visible immediately
		// to whoever is driving the program through a pipe.
		if err := out.Flush(); err != nil {
			return err
		}
	}
	if err := in.Err(); err != nil {
		return err
	}
	return out.Flush()
}

// ExecuteLine parses and executes a single command line and returns the reply
// lines. A blank line produces no reply.
func (s *Session) ExecuteLine(line string) ([]string, error) {
	tokens, err := protocol.Split(line)
	if err != nil {
		return []string{"ERR " + err.Error()}, nil
	}
	if len(tokens) == 0 {
		return nil, nil
	}
	reply, err := s.Execute(tokens[0], tokens[1:])
	if errors.Is(err, errExit) {
		return nil, err
	}
	if err != nil {
		return []string{errorLine(err)}, nil
	}
	return reply, nil
}

// errorLine formats an error for output, making sure it starts with an
// error tag.
func errorLine(err error) string {
	msg := err.Error()
	if strings.HasPrefix(msg, "ERR") || strings.HasPrefix(msg, "WRONGTYPE") {
		return msg
	}
	return "ERR " + msg
}

// handler executes one command and returns its reply lines.
type handler func(s *Session, args []string) ([]string, error)

// command describes one supported command.
type command struct {
	name    string
	minArgs int
	maxArgs int // -1 means unlimited
	run     handler
}

// commands is the command table. It is searched linearly (it is short), which
// keeps us away from the built-in map type as the assignment requires.
var commands = []command{
	{"SET", 2, 2, cmdSet},
	{"GET", 1, 1, cmdGet},
	{"DEL", 1, -1, cmdDel},
	{"EXISTS", 1, -1, cmdExists},
	{"MSET", 2, -1, cmdMSet},
	{"MGET", 1, -1, cmdMGet},
	{"EXPIRE", 2, 2, cmdExpire},
	{"TTL", 1, 1, cmdTTL},
	{"RANGE", 2, 2, cmdRange},
	{"BEGIN", 0, 0, cmdBegin},
	{"COMMIT", 0, 0, cmdCommit},
	{"ABORT", 0, 0, cmdAbort},
	{"HSET", 3, -1, cmdHSet},
	{"HGET", 2, 2, cmdHGet},
	{"HGETALL", 1, 1, cmdHGetAll},
	{"LPUSH", 2, -1, cmdLPush},
	{"RPUSH", 2, -1, cmdRPush},
	{"LPOP", 1, 1, cmdLPop},
	{"RPOP", 1, 1, cmdRPop},
	{"LRANGE", 3, 3, cmdLRange},
	{"INCR", 1, 1, cmdIncr},
	{"DECR", 1, 1, cmdDecr},
	{"FLUSHDB", 0, 0, cmdFlushDB},
	{"EXIT", 0, 0, cmdExit},
	{"QUIT", 0, 0, cmdExit},
}

// Execute runs the named command (case-insensitive) with args.
func (s *Session) Execute(name string, args []string) ([]string, error) {
	upper := strings.ToUpper(name)
	for _, c := range commands {
		if c.name != upper {
			continue
		}
		if len(args) < c.minArgs || (c.maxArgs >= 0 && len(args) > c.maxArgs) {
			return nil, fmt.Errorf("ERR wrong number of arguments for '%s' command", c.name)
		}
		return c.run(s, args)
	}
	return nil, fmt.Errorf("ERR unknown command '%s'", name)
}

// ---------------------------------------------------------------------------
// Reply helpers
// ---------------------------------------------------------------------------

var okReply = []string{"OK"}

// nilReply is how a missing value is shown: an empty line.
const nilReply = ""

func intReply(n int64) []string {
	return []string{strconv.FormatInt(n, 10)}
}

// listReply prints one value per line; an empty list prints an empty line so
// that every command produces at least one line of output.
func listReply(vals []string) []string {
	if len(vals) == 0 {
		return []string{nilReply}
	}
	return vals
}

// ---------------------------------------------------------------------------
// String commands
// ---------------------------------------------------------------------------

func cmdSet(s *Session, args []string) ([]string, error) {
	if err := s.db.Write([]string{store.OpSet, args[0], args[1]}); err != nil {
		return nil, err
	}
	return okReply, nil
}

func cmdGet(s *Session, args []string) ([]string, error) {
	v, ok, err := s.db.Get(args[0])
	if err != nil {
		return nil, err
	}
	if !ok {
		return []string{nilReply}, nil
	}
	return []string{v}, nil
}

func cmdDel(s *Session, args []string) ([]string, error) {
	var recs [][]string
	for _, k := range args {
		if s.db.Exists(k) && !containsKey(recs, k) {
			recs = append(recs, []string{store.OpDel, k})
		}
	}
	if err := s.db.Write(recs...); err != nil {
		return nil, err
	}
	return intReply(int64(len(recs))), nil
}

// containsKey reports whether one of recs already targets key.
func containsKey(recs [][]string, key string) bool {
	for _, r := range recs {
		if r[1] == key {
			return true
		}
	}
	return false
}

func cmdExists(s *Session, args []string) ([]string, error) {
	var n int64
	for _, k := range args {
		if s.db.Exists(k) {
			n++
		}
	}
	return intReply(n), nil
}

func cmdMSet(s *Session, args []string) ([]string, error) {
	if len(args)%2 != 0 {
		return nil, errors.New("ERR wrong number of arguments for 'MSET' command")
	}
	recs := make([][]string, 0, len(args)/2)
	for i := 0; i < len(args); i += 2 {
		recs = append(recs, []string{store.OpSet, args[i], args[i+1]})
	}
	// All pairs go to disk in a single append, so MSET is atomic.
	if err := s.db.Write(recs...); err != nil {
		return nil, err
	}
	return okReply, nil
}

func cmdMGet(s *Session, args []string) ([]string, error) {
	out := make([]string, len(args))
	for i, k := range args {
		v, ok, err := s.db.Get(k)
		if err == nil && ok {
			out[i] = v
		} else {
			out[i] = nilReply // missing keys and non-strings are nil, as in Redis
		}
	}
	return out, nil
}

func cmdIncr(s *Session, args []string) ([]string, error) {
	return incrBy(s, args[0], 1)
}

func cmdDecr(s *Session, args []string) ([]string, error) {
	return incrBy(s, args[0], -1)
}

// incrBy adds delta to the integer stored at key (0 if missing).
func incrBy(s *Session, key string, delta int64) ([]string, error) {
	cur, ok, err := s.db.Get(key)
	if err != nil {
		return nil, err
	}
	var n int64
	if ok {
		n, err = strconv.ParseInt(cur, 10, 64)
		if err != nil {
			return nil, errors.New("ERR value is not an integer or out of range")
		}
	}
	if (delta > 0 && n > (1<<63-1)-delta) || (delta < 0 && n < (-1<<63)-delta) {
		return nil, errors.New("ERR increment or decrement would overflow")
	}
	n += delta
	if err := s.db.Write([]string{store.OpSetKeepTTL, key, strconv.FormatInt(n, 10)}); err != nil {
		return nil, err
	}
	return intReply(n), nil
}

// ---------------------------------------------------------------------------
// Expiration
// ---------------------------------------------------------------------------

func cmdExpire(s *Session, args []string) ([]string, error) {
	secs, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil {
		return nil, errors.New("ERR value is not an integer or out of range")
	}
	if !s.db.Exists(args[0]) {
		return intReply(0), nil
	}
	var rec []string
	if secs <= 0 {
		rec = []string{store.OpDel, args[0]} // a non-positive TTL deletes the key
	} else {
		at := s.db.NowMillis() + secs*1000
		rec = []string{store.OpExpireAt, args[0], strconv.FormatInt(at, 10)}
	}
	if err := s.db.Write(rec); err != nil {
		return nil, err
	}
	return intReply(1), nil
}

func cmdTTL(s *Session, args []string) ([]string, error) {
	ms := s.db.TTL(args[0])
	if ms < 0 {
		return intReply(ms), nil // -1 no expiry, -2 missing
	}
	return intReply((ms + 500) / 1000), nil // round to the nearest second
}

// ---------------------------------------------------------------------------
// Range queries
// ---------------------------------------------------------------------------

// cmdRange prints the keys between start and end (inclusive) followed by END.
// An empty bound ("") is open.
func cmdRange(s *Session, args []string) ([]string, error) {
	return append(s.db.Keys(args[0], args[1]), "END"), nil
}

// ---------------------------------------------------------------------------
// Transactions
// ---------------------------------------------------------------------------

func cmdBegin(s *Session, _ []string) ([]string, error) {
	if err := s.db.Begin(); err != nil {
		return nil, err
	}
	return okReply, nil
}

func cmdCommit(s *Session, _ []string) ([]string, error) {
	if err := s.db.Commit(); err != nil {
		return nil, err
	}
	return okReply, nil
}

func cmdAbort(s *Session, _ []string) ([]string, error) {
	if err := s.db.Abort(); err != nil {
		return nil, err
	}
	return okReply, nil
}

// ---------------------------------------------------------------------------
// Hashes
// ---------------------------------------------------------------------------

// cmdHSet sets one or more field/value pairs and returns how many fields were
// newly created.
func cmdHSet(s *Session, args []string) ([]string, error) {
	key, pairs := args[0], args[1:]
	if len(pairs)%2 != 0 {
		return nil, errors.New("ERR wrong number of arguments for 'HSET' command")
	}
	var added int64
	recs := make([][]string, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		exists, err := s.db.HFieldExists(key, pairs[i])
		if err != nil {
			return nil, err
		}
		if !exists && !containsField(recs, pairs[i]) {
			added++
		}
		recs = append(recs, []string{store.OpHSet, key, pairs[i], pairs[i+1]})
	}
	if err := s.db.Write(recs...); err != nil {
		return nil, err
	}
	return intReply(added), nil
}

// containsField reports whether one of the HSET records already sets field.
func containsField(recs [][]string, field string) bool {
	for _, r := range recs {
		if r[2] == field {
			return true
		}
	}
	return false
}

func cmdHGet(s *Session, args []string) ([]string, error) {
	v, ok, err := s.db.HGet(args[0], args[1])
	if err != nil {
		return nil, err
	}
	if !ok {
		return []string{nilReply}, nil
	}
	return []string{v}, nil
}

// cmdHGetAll prints field and value on alternating lines.
func cmdHGetAll(s *Session, args []string) ([]string, error) {
	kv, err := s.db.HGetAll(args[0])
	if err != nil {
		return nil, err
	}
	return listReply(kv), nil
}

// ---------------------------------------------------------------------------
// Lists
// ---------------------------------------------------------------------------

func cmdLPush(s *Session, args []string) ([]string, error) {
	return push(s, store.OpLPush, args[0], args[1:])
}

func cmdRPush(s *Session, args []string) ([]string, error) {
	return push(s, store.OpRPush, args[0], args[1:])
}

// push adds values to one end of the list and returns the new length.
func push(s *Session, op, key string, vals []string) ([]string, error) {
	if _, err := s.db.LLen(key); err != nil {
		return nil, err // wrong type
	}
	recs := make([][]string, len(vals))
	for i, v := range vals {
		recs[i] = []string{op, key, v}
	}
	if err := s.db.Write(recs...); err != nil {
		return nil, err
	}
	n, err := s.db.LLen(key)
	if err != nil {
		return nil, err
	}
	return intReply(int64(n)), nil
}

func cmdLPop(s *Session, args []string) ([]string, error) {
	return pop(s, args[0], true)
}

func cmdRPop(s *Session, args []string) ([]string, error) {
	return pop(s, args[0], false)
}

// pop removes and prints an element from one end of the list.
func pop(s *Session, key string, left bool) ([]string, error) {
	v, ok, err := s.db.Peek(key, left)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []string{nilReply}, nil
	}
	op := store.OpRPop
	if left {
		op = store.OpLPop
	}
	if err := s.db.Write([]string{op, key}); err != nil {
		return nil, err
	}
	return []string{v}, nil
}

func cmdLRange(s *Session, args []string) ([]string, error) {
	start, err1 := strconv.Atoi(args[1])
	stop, err2 := strconv.Atoi(args[2])
	if err1 != nil || err2 != nil {
		return nil, errors.New("ERR value is not an integer or out of range")
	}
	vals, err := s.db.LRange(args[0], start, stop)
	if err != nil {
		return nil, err
	}
	return listReply(vals), nil
}

// ---------------------------------------------------------------------------
// Management
// ---------------------------------------------------------------------------

func cmdFlushDB(s *Session, _ []string) ([]string, error) {
	if err := s.db.Write([]string{store.OpFlush}); err != nil {
		return nil, err
	}
	return okReply, nil
}

func cmdExit(_ *Session, _ []string) ([]string, error) {
	return nil, errExit
}

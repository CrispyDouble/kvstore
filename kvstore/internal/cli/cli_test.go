package cli

import (
	"bytes"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"kvstore/internal/db"
)

// session opens a fresh database in a temporary directory.
func session(t *testing.T, path string) *Session {
	t.Helper()
	if path == "" {
		path = filepath.Join(t.TempDir(), "data.db")
	}
	d, err := db.Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return NewSession(d)
}

// exec runs one command line and returns its reply lines.
func exec(t *testing.T, s *Session, line string) []string {
	t.Helper()
	out, err := s.ExecuteLine(line)
	if err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	return out
}

// expect runs each line and checks the reply.
func expect(t *testing.T, s *Session, steps [][2]string) {
	t.Helper()
	for _, st := range steps {
		got := strings.Join(exec(t, s, st[0]), "\n")
		if got != st[1] {
			t.Errorf("%s => %q, want %q", st[0], got, st[1])
		}
	}
}

func TestBasicCommands(t *testing.T) {
	expect(t, session(t, ""), [][2]string{
		{"SET k v1", "OK"},
		{"GET k", "v1"},
		{"SET k v2", "OK"},
		{"GET k", "v2"},
		{"GET missing", ""},
		{"EXISTS k", "1"},
		{"DEL k", "1"},
		{"DEL k", "0"},
		{"EXISTS k", "0"},
		{"GET k", ""},
		{"set lower case", "OK"},
		{"get lower", "case"},
		{`SET q "two words"`, "OK"},
		{"GET q", "two words"},
	})
}

func TestMultiAndRange(t *testing.T) {
	expect(t, session(t, ""), [][2]string{
		{"MSET a 1 b 2 c 3 d 4 e 5", "OK"},
		{"MGET b a z", "2\n1\n"},
		{"RANGE b d", "b\nc\nd\nEND"},
		{`RANGE "" c`, "a\nb\nc\nEND"},
		{`RANGE d ""`, "d\ne\nEND"},
		{"RANGE x z", "END"},
		{"MSET a", "ERR wrong number of arguments for 'MSET' command"},
	})
}

func TestCountersHashesLists(t *testing.T) {
	expect(t, session(t, ""), [][2]string{
		{"INCR n", "1"},
		{"INCR n", "2"},
		{"DECR n", "1"},
		{"SET s abc", "OK"},
		{"INCR s", "ERR value is not an integer or out of range"},
		{"HSET h field1 hashval1", "1"},
		{"HSET h field2 hashval2 field1 again", "1"},
		{"HGET h field1", "again"},
		{"HGET h nope", ""},
		{"HGETALL h", "field1\nagain\nfield2\nhashval2"},
		{"GET h", "WRONGTYPE Operation against a key holding the wrong kind of value"},
		{"LPUSH l item1", "1"},
		{"RPUSH l item2", "2"},
		{"LPUSH l item3", "3"},
		{"LRANGE l 0 -1", "item3\nitem1\nitem2"},
		{"LPOP l", "item3"},
		{"RPOP l", "item2"},
		{"LRANGE l 0 0", "item1"},
		{"LPOP empty", ""},
		{"FLUSHDB", "OK"},
		{"EXISTS n h l", "0"},
	})
}

func TestExpireAndTTL(t *testing.T) {
	s := session(t, "")
	expect(t, s, [][2]string{
		{"SET k v", "OK"},
		{"TTL k", "-1"},
		{"EXPIRE missing 10", "0"},
		{"EXPIRE k 100", "1"},
		{"TTL k", "100"},
		{"TTL missing", "-2"},
		{"SET short v", "OK"},
		{"EXPIRE short 1", "1"},
		{"GET short", "v"},
	})
	time.Sleep(1100 * time.Millisecond)
	expect(t, s, [][2]string{
		{"GET short", ""},
		{"TTL short", "-2"},
	})
}

func TestTransactions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.db")
	s := session(t, path)
	expect(t, s, [][2]string{
		{"COMMIT", "ERR no transaction in progress"},
		{"BEGIN", "OK"},
		{"SET a 1", "OK"},
		{"GET a", "1"},
		{"ABORT", "OK"},
		{"GET a", ""},
		{"BEGIN", "OK"},
		{"SET b 2", "OK"},
		{"COMMIT", "OK"},
	})
	// A new session on the same file sees the committed write only.
	expect(t, session(t, path), [][2]string{{"GET a", ""}, {"GET b", "2"}})
}

func TestErrors(t *testing.T) {
	expect(t, session(t, ""), [][2]string{
		{"BOGUS", "ERR unknown command 'BOGUS'"},
		{"GET", "ERR wrong number of arguments for 'GET' command"},
		{`SET k "unterminated`, "ERR unterminated quoted string"},
	})
}

func TestRunLoop(t *testing.T) {
	s := session(t, "")
	in := strings.NewReader("SET a 1\n\nGET a\nEXIT\nGET a\n")
	var out bytes.Buffer
	if err := s.Run(in, &out, ""); err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if want := []string{"OK", "1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("output = %q, want %q (nothing after EXIT)", got, want)
	}
}

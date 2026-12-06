package protocol

import (
	"reflect"
	"testing"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"SET a 1", []string{"SET", "a", "1"}},
		{"  GET   key  ", []string{"GET", "key"}},
		{`RANGE "" c`, []string{"RANGE", "", "c"}},
		{`SET k "hello world"`, []string{"SET", "k", "hello world"}},
		{`SET k "say \"hi\""`, []string{"SET", "k", `say "hi"`}},
		{"", nil},
	}
	for _, tc := range tests {
		got, err := Split(tc.in)
		if err != nil {
			t.Fatalf("Split(%q) error: %v", tc.in, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Split(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSplitUnterminated(t *testing.T) {
	if _, err := Split(`SET k "oops`); err == nil {
		t.Fatal("expected an error for an unterminated quote")
	}
}

func TestJoinRoundTrip(t *testing.T) {
	in := []string{"SET", "key with space", "", "quote\"d", "new\nline", "tab\t"}
	got, err := Split(Join(in))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("round trip = %q, want %q", got, in)
	}
}

package store

import (
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"
)

// fakeClock is a controllable clock for testing expiration.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func mustApply(t *testing.T, s *Store, rec ...string) {
	t.Helper()
	if err := s.Apply(rec); err != nil {
		t.Fatalf("Apply(%q): %v", rec, err)
	}
}

func TestSetGetDel(t *testing.T) {
	s := New(nil)
	mustApply(t, s, OpSet, "k", "v1")
	mustApply(t, s, OpSet, "k", "v2")
	if v, ok, _ := s.Get("k"); !ok || v != "v2" {
		t.Fatalf("Get = %q, %v; want v2", v, ok)
	}
	mustApply(t, s, OpDel, "k")
	if s.Exists("k") {
		t.Fatal("key should be deleted")
	}
}

func TestExpiration(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	s := New(clk.now)
	mustApply(t, s, OpSet, "k", "v")
	if s.TTL("k") != -1 {
		t.Fatal("TTL without expiry should be -1")
	}
	at := clk.t.Add(2 * time.Second).UnixMilli()
	mustApply(t, s, OpExpireAt, "k", strconv.FormatInt(at, 10))
	if got := s.TTL("k"); got != 2000 {
		t.Fatalf("TTL = %d, want 2000", got)
	}
	clk.t = clk.t.Add(2 * time.Second)
	if s.Exists("k") || s.TTL("k") != -2 {
		t.Fatal("key should have expired")
	}
}

func TestSetKeepTTL(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	s := New(clk.now)
	mustApply(t, s, OpSet, "n", "1")
	mustApply(t, s, OpExpireAt, "n", strconv.FormatInt(clk.t.Add(time.Minute).UnixMilli(), 10))
	mustApply(t, s, OpSetKeepTTL, "n", "2")
	if s.TTL("n") <= 0 {
		t.Fatal("SETKEEPTTL should keep the TTL")
	}
	mustApply(t, s, OpSet, "n", "3")
	if s.TTL("n") != -1 {
		t.Fatal("SET should clear the TTL")
	}
}

func TestHash(t *testing.T) {
	s := New(nil)
	mustApply(t, s, OpHSet, "h", "b", "2")
	mustApply(t, s, OpHSet, "h", "a", "1")
	if v, ok, _ := s.HGet("h", "a"); !ok || v != "1" {
		t.Fatalf("HGet = %q, %v", v, ok)
	}
	all, _ := s.HGetAll("h")
	if want := []string{"a", "1", "b", "2"}; !reflect.DeepEqual(all, want) {
		t.Fatalf("HGetAll = %v, want %v", all, want)
	}
	if _, _, err := s.Get("h"); !errors.Is(err, ErrWrongType) {
		t.Fatal("GET on a hash should be a type error")
	}
}

func TestList(t *testing.T) {
	s := New(nil)
	mustApply(t, s, OpLPush, "l", "item1")
	mustApply(t, s, OpRPush, "l", "item2")
	mustApply(t, s, OpLPush, "l", "item3")
	got, _ := s.LRange("l", 0, -1)
	if want := []string{"item3", "item1", "item2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("LRange = %v, want %v", got, want)
	}
	if got, _ := s.LRange("l", -2, 10); !reflect.DeepEqual(got, []string{"item1", "item2"}) {
		t.Fatalf("LRange negative = %v", got)
	}
	mustApply(t, s, OpLPop, "l")
	mustApply(t, s, OpRPop, "l")
	mustApply(t, s, OpRPop, "l")
	if s.Exists("l") {
		t.Fatal("an emptied list should be removed")
	}
}

func TestKeysAndFlush(t *testing.T) {
	s := New(nil)
	for _, k := range []string{"c", "a", "b"} {
		mustApply(t, s, OpSet, k, "v")
	}
	if got := s.Keys("a", "b"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("Keys = %v", got)
	}
	mustApply(t, s, OpFlush)
	if len(s.Keys("", "")) != 0 {
		t.Fatal("FLUSHDB should remove every key")
	}
}

func TestCloneIsDeep(t *testing.T) {
	s := New(nil)
	mustApply(t, s, OpRPush, "l", "x")
	mustApply(t, s, OpHSet, "h", "f", "v")
	c := s.Clone()
	mustApply(t, c, OpRPush, "l", "y")
	mustApply(t, c, OpHSet, "h", "f", "changed")
	if n, _ := s.LLen("l"); n != 1 {
		t.Fatal("clone shares list storage with original")
	}
	if v, _, _ := s.HGet("h", "f"); v != "v" {
		t.Fatal("clone shares hash storage with original")
	}
}

func TestApplyRejectsBadRecords(t *testing.T) {
	s := New(nil)
	for _, rec := range [][]string{{}, {"NOPE"}, {OpSet, "only-key"}, {OpExpireAt, "k", "soon"}} {
		mustApply(t, s, OpSet, "k", "v")
		if err := s.Apply(rec); err == nil {
			t.Errorf("Apply(%q) should fail", rec)
		}
	}
}

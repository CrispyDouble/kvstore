package index

import (
	"reflect"
	"testing"
)

func TestSetGetOverwrite(t *testing.T) {
	ix := New[string]()
	if !ix.Set("b", "1") {
		t.Fatal("first Set should report a new key")
	}
	if ix.Set("b", "2") {
		t.Fatal("second Set should report an existing key")
	}
	if v, ok := ix.Get("b"); !ok || v != "2" {
		t.Fatalf("Get = %q, %v; want 2, true (last write wins)", v, ok)
	}
	if _, ok := ix.Get("missing"); ok {
		t.Fatal("Get on missing key should fail")
	}
}

func TestKeysStaySorted(t *testing.T) {
	ix := New[int]()
	for i, k := range []string{"d", "a", "c", "e", "b"} {
		ix.Set(k, i)
	}
	var got []string
	ix.Each(func(k string, _ int) bool { got = append(got, k); return true })
	want := []string{"a", "b", "c", "d", "e"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

func TestDelete(t *testing.T) {
	ix := New[int]()
	ix.Set("a", 1)
	ix.Set("b", 2)
	if !ix.Delete("a") || ix.Delete("a") {
		t.Fatal("Delete should succeed once")
	}
	if ix.Len() != 1 {
		t.Fatalf("Len = %d, want 1", ix.Len())
	}
	ix.Clear()
	if ix.Len() != 0 {
		t.Fatal("Clear should empty the index")
	}
}

func TestRange(t *testing.T) {
	ix := New[int]()
	for _, k := range []string{"a", "b", "c", "d", "e"} {
		ix.Set(k, 0)
	}
	tests := []struct {
		start, end string
		want       []string
	}{
		{"b", "d", []string{"b", "c", "d"}},
		{"", "c", []string{"a", "b", "c"}},
		{"d", "", []string{"d", "e"}},
		{"", "", []string{"a", "b", "c", "d", "e"}},
		{"bb", "cc", []string{"c"}},
		{"x", "z", nil},
	}
	for _, tc := range tests {
		var got []string
		ix.Range(tc.start, tc.end, func(k string, _ int) bool { got = append(got, k); return true })
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Range(%q, %q) = %v, want %v", tc.start, tc.end, got, tc.want)
		}
	}
}

func TestCloneIsIndependent(t *testing.T) {
	ix := New[int]()
	ix.Set("a", 1)
	c := ix.Clone(func(v int) int { return v })
	c.Set("a", 2)
	c.Set("b", 3)
	if v, _ := ix.Get("a"); v != 1 || ix.Len() != 1 {
		t.Fatal("modifying the clone changed the original")
	}
}

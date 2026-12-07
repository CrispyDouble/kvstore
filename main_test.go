package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestBinaryEndToEnd builds the program and drives it through STDIN/STDOUT
// the same way the black-box grader does, including a restart.
func TestBinaryEndToEnd(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "kvstore")
	if runtime.GOOS == "windows" {
		bin += ".exe" // Windows only runs files with an .exe extension
	}
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	run := func(input string) string {
		cmd := exec.Command(bin)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		return string(out)
	}

	if got := run("SET name alice\nGET name\nEXIT\n"); got != "OK\nalice\n" {
		t.Fatalf("first run output = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, dataFile)); err != nil {
		t.Fatalf("%s was not created: %v", dataFile, err)
	}
	if got := run("GET name\n"); got != "alice\n" {
		t.Fatalf("after restart output = %q, want value to persist", got)
	}
}

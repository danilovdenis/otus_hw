package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCmd(t *testing.T) {
	tests := []struct {
		name     string
		cmd      []string
		wantCode int
	}{
		{"success", []string{"/bin/true"}, 0},
		{"failure", []string{"/bin/false"}, 1},
		{"custom exit code", []string{"/bin/bash", "-c", "exit 42"}, 42},
		{"nonexistent command", []string{"/no/such/command"}, 127},
		{"empty command", nil, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code := RunCmd(tt.cmd, Environment{}); code != tt.wantCode {
				t.Errorf("RunCmd() = %d, want %d", code, tt.wantCode)
			}
		})
	}
}

func TestRunCmdEnvironment(t *testing.T) {
	t.Setenv("HW08_PASSTHROUGH", "keep me")
	t.Setenv("HW08_OVERRIDDEN", "parent value")
	t.Setenv("HW08_REMOVED", "parent value")

	program := `printf '%s|%s|%s\n' "$HW08_OVERRIDDEN" "$HW08_REMOVED" "$HW08_PASSTHROUGH"`

	out := captureStdout(t, func() int {
		return RunCmd(
			[]string{"/bin/bash", "-c", program},
			Environment{
				"HW08_OVERRIDDEN": {Value: "new value"},
				"HW08_REMOVED":    {NeedRemove: true},
				"HW08_ADDED":      {Value: "added"},
			},
		)
	})

	if want := "new value||keep me\n"; out != want {
		t.Errorf("child output = %q, want %q", out, want)
	}
}

func TestRunCmdStdinPassThrough(t *testing.T) {
	in, err := os.Open(filepath.Join("testdata", "echo.sh"))
	if err != nil {
		t.Fatalf("Open(): %v", err)
	}

	defer func() {
		_ = in.Close()
	}()

	out := captureStdout(t, func() int {
		savedStdin := os.Stdin
		os.Stdin = in

		defer func() {
			os.Stdin = savedStdin
		}()

		return RunCmd([]string{"/bin/cat", "-"}, Environment{})
	})

	if !strings.HasPrefix(out, "#!/usr/bin/env bash\n") {
		t.Errorf("cat output = %q, want echo.sh content", out)
	}
}

func TestBuildEnv(t *testing.T) {
	t.Setenv("HW08_KEEP", "keep")
	t.Setenv("HW08_REPLACE", "old")
	t.Setenv("HW08_REMOVE", "gone")

	result := buildEnv(Environment{
		"HW08_REPLACE": {Value: "new"},
		"HW08_REMOVE":  {NeedRemove: true},
		"HW08_ADD":     {Value: "added"},
	})

	entries := strings.Join(result, "\n")

	for _, want := range []string{"HW08_KEEP=keep", "HW08_REPLACE=new", "HW08_ADD=added"} {
		if !hasEntry(result, want) {
			t.Errorf("buildEnv() missing %q in:\n%s", want, entries)
		}
	}

	for _, entry := range result {
		if strings.HasPrefix(entry, "HW08_REMOVE=") {
			t.Errorf("buildEnv() must remove HW08_REMOVE, got:\n%s", entries)
		}
	}
}

func hasEntry(entries []string, want string) bool {
	for _, entry := range entries {
		if entry == want {
			return true
		}
	}

	return false
}

func captureStdout(t *testing.T, fn func() int) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Pipe(): %v", err)
	}

	saved := os.Stdout
	os.Stdout = w

	code := fn()

	if err := w.Close(); err != nil {
		t.Fatalf("Close(): %v", err)
	}

	os.Stdout = saved

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll(): %v", err)
	}

	if code != 0 {
		t.Fatalf("captured call returned %d, want 0", code)
	}

	return string(out)
}

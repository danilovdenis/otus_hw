package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			assert.Equal(t, tt.wantCode, RunCmd(tt.cmd, Environment{}))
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

	assert.Equal(t, "new value||keep me\n", out)
}

func TestRunCmdStdinPassThrough(t *testing.T) {
	in, err := os.Open(filepath.Join("testdata", "echo.sh"))
	require.NoError(t, err)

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

	assert.True(t, strings.HasPrefix(out, "#!/usr/bin/env bash\n"))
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

	assert.Contains(t, result, "HW08_KEEP=keep")
	assert.Contains(t, result, "HW08_REPLACE=new")
	assert.Contains(t, result, "HW08_ADD=added")

	for _, entry := range result {
		assert.False(t, strings.HasPrefix(entry, "HW08_REMOVE="))
	}
}

func captureStdout(t *testing.T, fn func() int) string {
	t.Helper()

	r, w, err := os.Pipe()
	require.NoError(t, err)

	saved := os.Stdout
	os.Stdout = w

	code := fn()

	require.NoError(t, w.Close())
	os.Stdout = saved

	out, err := io.ReadAll(r)
	require.NoError(t, err)
	require.Equal(t, 0, code)

	return string(out)
}

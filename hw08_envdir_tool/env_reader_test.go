package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadDir(t *testing.T) {
	env, err := ReadDir(filepath.Join("testdata", "env"))
	require.NoError(t, err)

	assert.Equal(t, Environment{
		"BAR":   {Value: "bar"},
		"EMPTY": {Value: ""},
		"FOO":   {Value: "   foo\nwith new line"},
		"HELLO": {Value: `"hello"`},
		"UNSET": {NeedRemove: true},
	}, env)
}

func TestReadDirCustom(t *testing.T) {
	dir := t.TempDir()

	files := map[string]string{
		"MULTILINE":  "first\nsecond\nthird\n",
		"NO_NEWLINE": "value",
		"TRAILING":   "value \t \t\ntl;dr",
		"NULS":       "a\x00b\x00",
		"ONLY_NL":    "\nbody",
		"EMPTY_FILE": "",
		"EMPTY_LINE": "\n",
	}

	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}

	require.NoError(t, os.Mkdir(filepath.Join(dir, "SUBDIR"), 0o755))

	env, err := ReadDir(dir)
	require.NoError(t, err)

	assert.Equal(t, Environment{
		"MULTILINE":  {Value: "first"},
		"NO_NEWLINE": {Value: "value"},
		"TRAILING":   {Value: "value"},
		"NULS":       {Value: "a\nb\n"},
		"ONLY_NL":    {Value: ""},
		"EMPTY_FILE": {NeedRemove: true},
		"EMPTY_LINE": {Value: ""},
	}, env)
}

func TestReadDirEmptyDir(t *testing.T) {
	env, err := ReadDir(t.TempDir())
	require.NoError(t, err)
	assert.Empty(t, env)
}

func TestReadDirErrors(t *testing.T) {
	t.Run("missing directory", func(t *testing.T) {
		_, err := ReadDir(filepath.Join(t.TempDir(), "no-such-dir"))
		require.Error(t, err)
	})

	t.Run("name contains equals", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "BAD=NAME"), []byte("v"), 0o644))

		_, err := ReadDir(dir)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ErrInvalidEnvName))
	})

	t.Run("unreadable file", func(t *testing.T) {
		dir := t.TempDir()

		broken := filepath.Join(dir, "BROKEN")
		require.NoError(t, os.WriteFile(broken, []byte("v"), 0o644))
		require.NoError(t, os.Chmod(broken, 0o000))
		t.Cleanup(func() { _ = os.Chmod(broken, 0o644) })

		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}

		_, err := ReadDir(dir)
		require.Error(t, err)
	})
}

func TestParseValue(t *testing.T) {
	tests := []struct {
		name       string
		data       string
		wantValue  string
		wantRemove bool
	}{
		{"empty file removes", "", "", true},
		{"plain", "value\n", "value", false},
		{"first line only", "a\nb", "a", false},
		{"nul to newline", "x\x00y", "x\ny", false},
		{"trims trailing spaces and tabs", "v \t\t", "v", false},
		{"keeps leading spaces", "  v", "  v", false},
		{"newline only first line", "\nrest", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, needRemove := parseValue([]byte(tt.data))
			assert.Equal(t, tt.wantValue, value)
			assert.Equal(t, tt.wantRemove, needRemove)
		})
	}
}

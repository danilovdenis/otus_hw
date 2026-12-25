package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadDir(t *testing.T) {
	env, err := ReadDir(filepath.Join("testdata", "env"))
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}

	want := Environment{
		"BAR":   {Value: "bar"},
		"EMPTY": {Value: ""},
		"FOO":   {Value: "   foo\nwith new line"},
		"HELLO": {Value: `"hello"`},
		"UNSET": {NeedRemove: true},
	}

	if !reflect.DeepEqual(env, want) {
		t.Errorf("ReadDir() = %#v, want %#v", env, want)
	}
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
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("WriteFile(%q): %v", name, err)
		}
	}

	if err := os.Mkdir(filepath.Join(dir, "SUBDIR"), 0o755); err != nil {
		t.Fatalf("Mkdir(): %v", err)
	}

	env, err := ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}

	want := Environment{
		"MULTILINE":  {Value: "first"},
		"NO_NEWLINE": {Value: "value"},
		"TRAILING":   {Value: "value"},
		"NULS":       {Value: "a\nb\n"},
		"ONLY_NL":    {Value: ""},
		"EMPTY_FILE": {NeedRemove: true},
		"EMPTY_LINE": {Value: ""},
	}

	if !reflect.DeepEqual(env, want) {
		t.Errorf("ReadDir() = %#v, want %#v", env, want)
	}
}

func TestReadDirEmptyDir(t *testing.T) {
	env, err := ReadDir(t.TempDir())
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}

	if len(env) != 0 {
		t.Errorf("ReadDir() = %#v, want empty", env)
	}
}

func TestReadDirErrors(t *testing.T) {
	t.Run("missing directory", func(t *testing.T) {
		if _, err := ReadDir(filepath.Join(t.TempDir(), "no-such-dir")); err == nil {
			t.Fatal("ReadDir() = nil, want error")
		}
	})

	t.Run("name contains equals", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "BAD=NAME"), []byte("v"), 0o644); err != nil {
			t.Fatalf("WriteFile(): %v", err)
		}

		_, err := ReadDir(dir)
		if !errors.Is(err, ErrInvalidEnvName) {
			t.Fatalf("ReadDir() error = %v, want ErrInvalidEnvName", err)
		}
	})

	t.Run("unreadable file", func(t *testing.T) {
		dir := t.TempDir()

		broken := filepath.Join(dir, "BROKEN")
		if err := os.WriteFile(broken, []byte("v"), 0o644); err != nil {
			t.Fatalf("WriteFile(): %v", err)
		}

		if err := os.Chmod(broken, 0o000); err != nil {
			t.Fatalf("Chmod(): %v", err)
		}

		t.Cleanup(func() { _ = os.Chmod(broken, 0o644) })

		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}

		if _, err := ReadDir(dir); err == nil {
			t.Fatal("ReadDir() = nil, want error")
		}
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
			if value != tt.wantValue {
				t.Errorf("parseValue() value = %q, want %q", value, tt.wantValue)
			}

			if needRemove != tt.wantRemove {
				t.Errorf("parseValue() needRemove = %v, want %v", needRemove, tt.wantRemove)
			}
		})
	}
}

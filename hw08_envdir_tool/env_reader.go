package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var ErrInvalidEnvName = errors.New("invalid environment variable name")

type Environment map[string]EnvValue

// EnvValue helps to distinguish between empty files and files with the first empty line.
type EnvValue struct {
	Value      string
	NeedRemove bool
}

// ReadDir reads a specified directory and returns map of env variables.
// Variables represented as files where filename is name of variable, file first line is a value.
func ReadDir(dir string) (Environment, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	env := make(Environment, len(entries))

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()

		if strings.Contains(name, "=") {
			return nil, fmt.Errorf("%w: %q must not contain '='", ErrInvalidEnvName, name)
		}

		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}

		value, needRemove := parseValue(data)

		env[name] = EnvValue{Value: value, NeedRemove: needRemove}
	}

	return env, nil
}

func parseValue(data []byte) (value string, needRemove bool) {
	if len(data) == 0 {
		return "", true
	}

	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		data = data[:i]
	}

	data = bytes.ReplaceAll(data, []byte{0}, []byte("\n"))

	return strings.TrimRight(string(data), " \t"), false
}

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// RunCmd runs a command + arguments (cmd) with environment variables from env.
func RunCmd(cmd []string, env Environment) (returnCode int) {
	if len(cmd) == 0 {
		_, err := fmt.Fprintln(os.Stderr, "envdir: no command specified")
		if err != nil {
			return 0
		}
		return 1
	}

	child := exec.Command(cmd[0], cmd[1:]...) //nolint:gosec
	child.Env = buildEnv(env)
	child.Stdin = os.Stdin
	child.Stdout = os.Stdout
	child.Stderr = os.Stderr

	err := child.Run()
	if err == nil {
		return 0
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}

	_, err = fmt.Fprintf(os.Stderr, "envdir: %v\n", err)
	if err != nil {
		return 0
	}

	if errors.Is(err, os.ErrPermission) {
		return 126
	}

	return 127
}

// buildEnv merge process envs with files envs.
func buildEnv(env Environment) []string {
	parent := os.Environ()

	result := make([]string, 0, len(parent)+len(env))
	applied := make(map[string]bool, len(env))

	for _, entry := range parent {
		name, _, _ := strings.Cut(entry, "=")

		value, overridden := env[name]
		if !overridden {
			result = append(result, entry)

			continue
		}

		applied[name] = true

		if value.NeedRemove {
			continue
		}

		result = append(result, name+"="+value.Value)
	}

	for name, value := range env {
		if applied[name] || value.NeedRemove {
			continue
		}

		result = append(result, name+"="+value.Value)
	}

	return result
}

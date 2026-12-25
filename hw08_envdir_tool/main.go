package main

import (
	"fmt"
	"os"
)

func main() {
	args := os.Args[1:]

	if len(args) < 2 {
		_, err := fmt.Fprintln(os.Stderr, "usage: envdir <env dir> <command> [args...]")
		if err != nil {
			return
		}
		os.Exit(1)
	}

	env, err := ReadDir(args[0])
	if err != nil {
		_, err := fmt.Fprintf(os.Stderr, "go-envdir: %v\n", err)
		if err != nil {
			return
		}
		os.Exit(1)
	}

	os.Exit(RunCmd(args[1:], env))
}

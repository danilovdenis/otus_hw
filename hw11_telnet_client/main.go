package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	os.Exit(run())
}

func run() int {
	var timeout time.Duration
	flag.DurationVar(&timeout, "timeout", 10*time.Second, "connection timeout")
	flag.Parse()

	if flag.NArg() != 2 {
		_, err := fmt.Fprintln(os.Stderr, "usage: go-telnet [--timeout=10s] host port")
		if err != nil {
			return 0
		}
		return 1
	}

	address := net.JoinHostPort(flag.Arg(0), flag.Arg(1))

	client := NewTelnetClient(address, timeout, os.Stdin, os.Stdout)
	if err := client.Connect(); err != nil {
		_, err := fmt.Fprintf(os.Stderr, "...%v\n", err)
		if err != nil {
			return 0
		}
		return 1
	}
	defer client.Close()

	_, err := fmt.Fprintf(os.Stderr, "...Connected to %s\n", address)
	if err != nil {
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sendErr := make(chan error, 1)
	go func() {
		sendErr <- client.Send()
	}()

	receiveErr := make(chan error, 1)
	go func() {
		receiveErr <- client.Receive()
	}()

	select {
	case <-ctx.Done():
	case err := <-receiveErr:
		if err != nil {
			_, err := fmt.Fprintf(os.Stderr, "...%v\n", err)
			if err != nil {
				return 0
			}
			return 1
		}
		_, err = fmt.Fprintln(os.Stderr, "...Connection was closed by peer")
		if err != nil {
			return 0
		}
	case err := <-sendErr:
		if err != nil {
			_, err := fmt.Fprintf(os.Stderr, "...%v\n", err)
			if err != nil {
				return 0
			}
			return 1
		}
		_, err = fmt.Fprintln(os.Stderr, "...EOF")
		if err != nil {
			return 0
		}
		select {
		case <-receiveErr:
		case <-time.After(200 * time.Millisecond):
		}
	}
	return 0
}

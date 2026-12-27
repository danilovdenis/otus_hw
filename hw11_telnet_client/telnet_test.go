package main

import (
	"bytes"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTelnetClient(t *testing.T) {
	t.Run("basic", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:")
		require.NoError(t, err)
		defer func() { require.NoError(t, l.Close()) }()

		var wg sync.WaitGroup
		wg.Add(2)

		go func() {
			defer wg.Done()

			in := &bytes.Buffer{}
			out := &bytes.Buffer{}

			timeout, err := time.ParseDuration("10s")
			require.NoError(t, err)

			client := NewTelnetClient(l.Addr().String(), timeout, io.NopCloser(in), out)
			require.NoError(t, client.Connect())
			defer func() { require.NoError(t, client.Close()) }()

			in.WriteString("hello\n")
			err = client.Send()
			require.NoError(t, err)

			err = client.Receive()
			require.NoError(t, err)
			require.Equal(t, "world\n", out.String())
		}()

		go func() {
			defer wg.Done()

			conn, err := l.Accept()
			require.NoError(t, err)
			require.NotNil(t, conn)
			defer func() { require.NoError(t, conn.Close()) }()

			request := make([]byte, 1024)
			n, err := conn.Read(request)
			require.NoError(t, err)
			require.Equal(t, "hello\n", string(request)[:n])

			n, err = conn.Write([]byte("world\n"))
			require.NoError(t, err)
			require.NotEqual(t, 0, n)
		}()

		wg.Wait()
	})
}

func TestTelnetClientReceive(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:")
	require.NoError(t, err)
	defer func() { require.NoError(t, l.Close()) }()

	go func() {
		conn, err := l.Accept()
		require.NoError(t, err)
		defer func() { require.NoError(t, conn.Close()) }()

		_, err = conn.Write([]byte("hello\nfrom server\n"))
		require.NoError(t, err)
	}()

	out := &bytes.Buffer{}
	client := NewTelnetClient(l.Addr().String(), time.Second*10, io.NopCloser(&bytes.Buffer{}), out)
	require.NoError(t, client.Connect())
	defer func() { require.NoError(t, client.Close()) }()

	require.NoError(t, client.Receive())
	require.Equal(t, "hello\nfrom server\n", out.String())
}

func TestTelnetClientSend(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:")
	require.NoError(t, err)
	defer func() { require.NoError(t, l.Close()) }()

	var wg sync.WaitGroup
	wg.Add(1)

	go func() {
		defer wg.Done()

		conn, err := l.Accept()
		require.NoError(t, err)
		defer func() { require.NoError(t, conn.Close()) }()

		request := make([]byte, 1024)
		n, err := conn.Read(request)
		require.NoError(t, err)
		require.Equal(t, "ping\n", string(request[:n]))
	}()

	in := io.NopCloser(strings.NewReader("ping\n"))
	client := NewTelnetClient(l.Addr().String(), time.Second*10, in, &bytes.Buffer{})
	require.NoError(t, client.Connect())
	defer func() { require.NoError(t, client.Close()) }()

	require.NoError(t, client.Send())
	wg.Wait()
}

func TestTelnetClientConnectRefused(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:")
	require.NoError(t, err)
	address := l.Addr().String()
	require.NoError(t, l.Close())

	client := NewTelnetClient(address, time.Second, io.NopCloser(&bytes.Buffer{}), &bytes.Buffer{})
	require.Error(t, client.Connect())
}

func TestTelnetClientConnectTimeout(t *testing.T) {
	client := NewTelnetClient("192.0.2.1:1", time.Millisecond*100, io.NopCloser(&bytes.Buffer{}), &bytes.Buffer{})
	require.Error(t, client.Connect())
}

func TestTelnetClientSendAfterPeerClose(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:")
	require.NoError(t, err)
	defer func() { require.NoError(t, l.Close()) }()

	go func() {
		conn, err := l.Accept()
		require.NoError(t, err)

		request := make([]byte, 1024)
		_, err = conn.Read(request)
		require.NoError(t, err)
		require.NoError(t, conn.Close())
	}()

	client := NewTelnetClient(l.Addr().String(), time.Second*10, io.NopCloser(infiniteReader{}), &bytes.Buffer{})
	require.NoError(t, client.Connect())
	defer func() { require.NoError(t, client.Close()) }()

	sendDone := make(chan error, 1)
	go func() {
		sendDone <- client.Send()
	}()

	select {
	case err := <-sendDone:
		require.Error(t, err)
	case <-time.After(time.Second * 5):
		t.Fatal("expected send error after peer close")
	}
}

type infiniteReader struct{}

func (infiniteReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}

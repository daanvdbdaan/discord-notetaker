package shared

import (
	"bufio"
	"context"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOneProcessServesSeveralClients(t *testing.T) {
	e := NewEndpoint("token-" + t.Name())
	listener, err := e.Listen()
	require.NoError(t, err)
	_, err = e.Listen()
	require.Error(t, err, "a second process must not start")

	stopped := make(chan struct{})
	var clients atomic.Int32
	go func() {
		e.Serve(context.Background(), listener, 300*time.Millisecond, func(c net.Conn) {
			clients.Add(1)
			_, _ = io.Copy(c, c)
		})
		close(stopped)
	}()

	first, err := e.Dial()
	require.NoError(t, err)
	second, err := e.Dial()
	require.NoError(t, err)
	for _, c := range []net.Conn{first, second} {
		_, err = io.WriteString(c, "hello\n")
		require.NoError(t, err)
		line, err := bufio.NewReader(c).ReadString('\n')
		require.NoError(t, err)
		require.Equal(t, "hello\n", line)
	}
	require.EqualValues(t, 2, clients.Load())

	_ = first.Close()
	select {
	case <-stopped:
		t.Fatal("stopped while a client was still connected")
	case <-time.After(600 * time.Millisecond):
	}
	_ = second.Close()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("kept running without clients")
	}
}

func TestStrangersGetNothing(t *testing.T) {
	e := NewEndpoint("token-" + t.Name())
	listener, err := e.Listen()
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go e.Serve(ctx, listener, time.Minute, func(net.Conn) { t.Error("a stranger got in") })

	conn, err := net.Dial("tcp", e.Address)
	require.NoError(t, err)
	// What a web page could send to a local port
	_, _ = io.WriteString(conn, "POST / HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n"+strings.Repeat("{\"jsonrpc\":\"2.0\"}\n", 10))
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	answer, _ := io.ReadAll(conn)
	require.Empty(t, answer)

	other := NewEndpoint("another token")
	other.Address = e.Address
	_, err = other.Dial()
	require.Error(t, err)
}

func TestBridge(t *testing.T) {
	near, far := net.Pipe()
	in, inWriter := io.Pipe()
	var out strings.Builder
	finished := make(chan struct{})
	go func() { Bridge(near, in, &out); close(finished) }()

	go func() { _, _ = io.WriteString(inWriter, "\xef\xbb\xbfquestion\n") }()
	line, err := bufio.NewReader(far).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "question\n", line)
	_, err = io.WriteString(far, "answer\n")
	require.NoError(t, err)
	_ = far.Close()
	<-finished
	require.Equal(t, "answer\n", out.String())
}

// Package shared lets several MCP clients use one bot.
//
// Claude Desktop can start the program more than once. Discord allows a bot
// account in a call only once, so two copies would keep throwing each other
// out. One background process therefore holds the Discord connection, and every
// started program only passes messages between its client and that process.
package shared

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

const handshakeTimeout = 5 * time.Second

// Endpoint is where the background process of one bot listens. Both sides
// derive it from the bot token, so nothing has to be exchanged or stored.
type Endpoint struct {
	Address string
	key     []byte
}

// NewEndpoint returns the endpoint for a bot token
func NewEndpoint(token string) Endpoint {
	sum := sha256.Sum256([]byte("discord-notetaker\x00" + token))
	port := 20000 + int(binary.BigEndian.Uint16(sum[:2]))%20000
	return Endpoint{Address: fmt.Sprintf("127.0.0.1:%d", port), key: sum[2:]}
}

// Other programs and web pages can reach a local port too. These proofs show
// both sides that the other one knows the token.
func (e Endpoint) proof(side string) string {
	mac := hmac.New(sha256.New, e.key)
	mac.Write([]byte(side))
	return hex.EncodeToString(mac.Sum(nil))
}

// Listen claims the endpoint. It fails when a background process already runs.
func (e Endpoint) Listen() (net.Listener, error) {
	return net.Listen("tcp", e.Address)
}

// Dial connects to the background process
func (e Endpoint) Dial() (net.Conn, error) {
	conn, err := net.DialTimeout("tcp", e.Address, time.Second)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(handshakeTimeout))
	if _, err = io.WriteString(conn, e.proof("client")+"\n"); err == nil {
		err = expectLine(conn, e.proof("server"))
	}
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("another program uses %s: %w", e.Address, err)
	}
	return conn, conn.SetDeadline(time.Time{})
}

func (e Endpoint) accept(conn net.Conn) error {
	_ = conn.SetDeadline(time.Now().Add(handshakeTimeout))
	if err := expectLine(conn, e.proof("client")); err != nil {
		return err
	}
	if _, err := io.WriteString(conn, e.proof("server")+"\n"); err != nil {
		return err
	}
	return conn.SetDeadline(time.Time{})
}

// expectLine reads exactly one line and nothing after it
func expectLine(r io.Reader, want string) error {
	got := make([]byte, len(want)+1)
	if _, err := io.ReadFull(r, got); err != nil {
		return err
	}
	if !hmac.Equal(got, []byte(want+"\n")) {
		return errors.New("unexpected answer")
	}
	return nil
}

// Serve hands every client to handle until the context ends or nobody has been
// connected for the idle time.
func (e Endpoint) Serve(ctx context.Context, listener net.Listener, idle time.Duration, handle func(net.Conn)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()

	var mu sync.Mutex
	clients := 0
	timer := time.AfterFunc(idle, cancel)
	count := func(change int) {
		mu.Lock()
		defer mu.Unlock()
		clients += change
		if clients > 0 {
			timer.Stop()
		} else {
			timer.Reset(idle)
		}
	}

	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = conn.Close() }()
			if e.accept(conn) != nil {
				return
			}
			count(1)
			defer count(-1)
			handle(conn)
		}()
	}
}

// withoutBOM drops the byte order mark that programs on .NET Framework, such as
// Windows PowerShell, put before the first message
func withoutBOM(in io.Reader) io.Reader {
	const bom = "\xef\xbb\xbf"
	r := bufio.NewReader(in)
	if start, _ := r.Peek(len(bom)); string(start) == bom {
		_, _ = r.Discard(len(bom))
	}
	return r
}

// Bridge passes messages between a client and the background process until
// either side stops.
func Bridge(conn net.Conn, in io.Reader, out io.Writer) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(conn, withoutBOM(in))
		done <- struct{}{}
	}()
	go func() {
		// Pass on whole lines, because a line is one MCP message
		reader := bufio.NewReader(conn)
		for {
			line, err := reader.ReadString('\n')
			if strings.HasSuffix(line, "\n") {
				if _, werr := io.WriteString(out, line); werr != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		done <- struct{}{}
	}()
	<-done
	_ = conn.Close()
}

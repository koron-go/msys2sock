package msys2sock

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func serveEcho(t *testing.T, ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				t.Errorf("failed to accept: %s", err)
			}
			break
		}
		go func(conn net.Conn) {
			defer conn.Close()
			var buf [256]byte
			for {
				n, err := conn.Read(buf[:])
				if err != nil {
					if !errors.Is(err, io.EOF) {
						t.Errorf("failed to read: %s", err)
					}
					break
				}
				_, err = conn.Write(buf[0:n])
				if err != nil {
					t.Errorf("failed to write: %s", err)
					break
				}
			}
		}(conn)
	}
}

func socketName(t *testing.T) string {
	tmpdir := t.TempDir()
	return filepath.Join(tmpdir, strings.ReplaceAll(t.Name(), "/", "_")+".sock")
}

func setupHelper(t *testing.T) (server net.Listener, client net.Conn) {
	t.Helper()
	sockname := socketName(t)

	server, err := Listen(sockname)
	if err != nil {
		t.Fatal(err)
	}
	go serveEcho(t, server)
	t.Cleanup(func() { server.Close() })

	client, err = Dial(sockname)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })

	return server, client
}

func TestLoopback(t *testing.T) {
	t.Run("connectivity", func(t *testing.T) {
		setupHelper(t)
	})

	t.Run("echo", func(t *testing.T) {
		_, client := setupHelper(t)
		bwant := []byte("Hello")
		_, err := client.Write(bwant)
		if err != nil {
			t.Fatal(err)
		}
		bgot := make([]byte, len(bwant))
		_, err = io.ReadFull(client, bgot)
		if err != nil {
			t.Fatal(err)
		}
		want, got := string(bwant), string(bgot)
		if want != got {
			t.Errorf("unexpected: want=%q got=%q", want, got)
		}
	})

	t.Run("peercreds", func(t *testing.T) {
		server, client := setupHelper(t)
		serverCreds := server.(*listener).serverCreds
		clientCreds := PeerCreds(client)
		if clientCreds != serverCreds {
			t.Errorf("creds mismatch: serverCreds=%+v clientCreds=%+v", serverCreds, clientCreds)
		}
	})
}

func TestStaledSocket(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr()
	ln.Close()

	// Create staled socket file.
	sockname := socketName(t)
	secret := [16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	f, err := createSocketFile(sockname, addr, secret)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Cleanup(func() { os.Remove(sockname) })

	// Try to dial
	conn, err := DialTimeout(sockname, 100*time.Millisecond)
	if err == nil {
		conn.Close()
		t.Fatal("unintended success")
	}
	t.Logf("got expected error: %s", err)
}

package msys2sock

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
	"time"
)

const (
	defaultUID = 1000
	defaultGID = 1000
)

type listener struct {
	net.Listener
	secret [16]byte
	path   string
	file   *os.File

	serverCreds Creds
}

var _ net.Listener = (*listener)(nil)

func Listen(path string) (net.Listener, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	var secret [16]byte
	if _, err := rand.Read(secret[:]); err != nil {
		l.Close()
		return nil, err
	}
	f, err := createSocketFile(path, l.Addr(), secret)
	if err != nil {
		l.Close()
		return nil, err
	}

	return &listener{
		Listener: l,
		secret:   secret,
		path:     path,
		file:     f,
		serverCreds: Creds{
			PID: uint32(os.Getpid()),
			UID: defaultUID,
			GID: defaultGID,
		},
	}, nil
}

func (l *listener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}

	var clientSecret [16]byte
	if _, err := io.ReadFull(conn, clientSecret[:]); err != nil {
		conn.Close()
		return nil, err
	}
	if clientSecret != l.secret {
		conn.Close()
		return nil, errors.New("invalid secret")
	}

	_, err = conn.Write(l.secret[:])
	if err != nil {
		conn.Close()
		return nil, err
	}

	var clientCreds [12]byte
	_, err = io.ReadFull(conn, clientCreds[:])
	if err != nil {
		conn.Close()
		return nil, err
	}

	serverCreds := l.serverCreds.bytes()
	_, err = conn.Write(serverCreds[:])
	if err != nil {
		conn.Close()
		return nil, err
	}

	return &acceptedConn{
		Conn:        conn,
		clientCreds: parseCreds(clientCreds),
	}, nil
}

func (l *listener) Close() error {
	err1 := l.file.Close()
	err2 := os.Remove(l.path)
	err3 := l.Listener.Close()
	return errors.Join(err1, err2, err3)
}

func (l *listener) ServerCreds() Creds { return l.serverCreds }

func createSocketFile(name string, addr net.Addr, secret [16]byte) (*os.File, error) {
	tcpaddr, ok := addr.(*net.TCPAddr)
	if !ok {
		return nil, fmt.Errorf("not TCP address: %s", addr)
	}

	ptr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(ptr,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_DELETE,
		nil,
		syscall.CREATE_NEW,
		syscall.FILE_ATTRIBUTE_SYSTEM,
		0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), name)

	_, err1 := fmt.Fprintf(f, "!<socket >%d s %08X-%08X-%08X-%08X\x00", tcpaddr.Port,
		binary.LittleEndian.Uint32(secret[0:4]),
		binary.LittleEndian.Uint32(secret[4:8]),
		binary.LittleEndian.Uint32(secret[8:12]),
		binary.LittleEndian.Uint32(secret[12:16]))
	err2 := f.Sync()
	if err := errors.Join(err1, err2); err != nil {
		f.Close()
		os.Remove(name)
		return nil, err
	}

	return f, nil
}

func Dial(path string) (net.Conn, error) {
	return DialTimeout(path, 0)
}

func DialTimeout(path string, timeout time.Duration) (net.Conn, error) {
	// TODO:
	return nil, nil
}

type acceptedConn struct {
	net.Conn

	clientCreds Creds
}

var _ net.Conn = (*acceptedConn)(nil)

type dialedConn struct {
	net.Conn

	serverCreds Creds
}

var _ net.Conn = (*dialedConn)(nil)

func PeerCreds(conn net.Conn) Creds {
	switch c := conn.(type) {
	case *acceptedConn:
		return c.clientCreds
	case *dialedConn:
		return c.serverCreds
	default:
		return Creds{}
	}
}

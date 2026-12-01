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
)

const (
	defaultUID = 1000
	defaultGID = 1000
)

type listener struct {
	net.Listener
	secret [16]byte
	path   string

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
		return nil, err
	}
	err = createSocketFile(path, l.Addr(), secret)
	if err != nil {
		l.Close()
		return nil, err
	}
	return &listener{
		Listener: l,
		secret:   secret,
		path:     path,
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

	return &clientConn{
		Conn:        conn,
		clientCreds: parseCreds(clientCreds),
	}, nil
}

func (l *listener) Close() error {
	err1 := deleteSocketFile(l.path)
	err2 := l.Listener.Close()
	return errors.Join(err1, err2)
}

func (l *listener) ServerCreds() Creds { return l.serverCreds }

func setSystemFile(f *os.File) error {
	p, err := syscall.UTF16PtrFromString(f.Name())
	if err != nil {
		return err
	}
	return syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_SYSTEM)
}

func createSocketFile(path string, addr net.Addr, secret [16]byte) error {
	tcpaddr, ok := addr.(*net.TCPAddr)
	if !ok {
		return fmt.Errorf("not TCP address: %s", addr)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}

	if err := setSystemFile(f); err != nil {
		err1 := f.Close()
		err2 := os.Remove(path)
		return errors.Join(err, err1, err2)
	}

	defer f.Close()

	fmt.Fprintf(f, "!<socket >%d s %08X-%08X-%08X-%08X\x00", tcpaddr.Port,
		binary.LittleEndian.Uint32(secret[0:4]),
		binary.LittleEndian.Uint32(secret[4:8]),
		binary.LittleEndian.Uint32(secret[8:12]),
		binary.LittleEndian.Uint32(secret[12:16]))

	return nil
}

func deleteSocketFile(path string) error {
	return os.Remove(path)
}

type clientConn struct {
	net.Conn

	clientCreds Creds
}

var _ net.Conn = (*clientConn)(nil)

func ClientCreds(conn net.Conn) Creds {
	c, ok := conn.(*clientConn)
	if !ok {
		return Creds{}
	}
	return c.clientCreds
}

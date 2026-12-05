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

	socketInfoFormat = "!<socket >%d s %08X-%08X-%08X-%08X\x00"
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

	_, err1 := fmt.Fprintf(f, socketInfoFormat, tcpaddr.Port,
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

type socketInfo struct {
	addr   net.Addr
	secret [16]byte
}

func openSocketFile(name string) (*socketInfo, error) {
	// Open the socket file
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// Check system attribute
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info); err != nil {
		return nil, err
	}
	if info.FileAttributes&syscall.FILE_ATTRIBUTE_SYSTEM == 0 {
		return nil, errors.New("not a system file")
	}
	// Read the connect information
	var (
		port   uint16
		secret [4]uint32
	)
	_, err = fmt.Fscanf(f, socketInfoFormat, &port, &secret[0], &secret[1], &secret[2], &secret[3])
	if err != nil {
		return nil, err
	}

	// Build socket information
	var si socketInfo
	si.addr, err = net.ResolveTCPAddr("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint32(si.secret[0:4], secret[0])
	binary.LittleEndian.PutUint32(si.secret[4:8], secret[1])
	binary.LittleEndian.PutUint32(si.secret[8:12], secret[2])
	binary.LittleEndian.PutUint32(si.secret[12:16], secret[3])
	return &si, nil
}

func Dial(path string) (net.Conn, error) {
	return DialTimeout(path, 0)
}

func DialTimeout(path string, timeout time.Duration) (net.Conn, error) {
	si, err := openSocketFile(path)
	if err != nil {
		return nil, err
	}

	conn, err := net.DialTimeout(si.addr.Network(), si.addr.String(), timeout)
	if err != nil {
		return nil, err
	}
	if timeout > 0 {
		conn.SetDeadline(time.Now().Add(timeout))
	}

	// Handshake 1/2: secret
	var (
		serverSecret [16]byte
		serverCreds  [12]byte
	)
	if _, err := conn.Write(si.secret[:]); err != nil {
		conn.Close()
		return nil, err
	}
	if _, err := io.ReadFull(conn, serverSecret[:]); err != nil {
		conn.Close()
		return nil, err
	}
	if serverSecret != si.secret {
		conn.Close()
		return nil, errors.New("invalid secret")
	}

	// Handshake 2/2: creds
	clientCreds := Creds{
		PID: uint32(os.Getpid()),
		UID: defaultUID,
		GID: defaultGID,
	}.bytes()
	if _, err := conn.Write(clientCreds[:]); err != nil {
		conn.Close()
		return nil, err
	}
	if _, err := io.ReadFull(conn, serverCreds[:]); err != nil {
		conn.Close()
		return nil, err
	}

	conn.SetDeadline(time.Time{})
	return &dialedConn{
		Conn:        conn,
		serverCreds: parseCreds(serverCreds),
	}, nil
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

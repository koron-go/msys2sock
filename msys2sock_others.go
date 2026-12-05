//go:build !windows

package msys2sock

import (
	"errors"
	"net"
	"time"
)

var errNotSupported = errors.New("msys2sock is not supported on this platform")

func Listen(path string) (net.Listener, error) {
	return nil, errNotSupported
}

func Dial(path string) (net.Conn, error) {
	return nil, errNotSupported
}

func DialTimeout(path string, timeout time.Duration) (net.Conn, error) {
	return nil, errNotSupported
}

func PeerCreds(conn net.Conn) Creds {
	return Creds{}
}

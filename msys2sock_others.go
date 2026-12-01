//go:build !windows

package msys2sock

import (
	"errors"
	"net"
)

var errNotSupported = errors.New("msys2sock is not supported on this platform")

func Listen(path string) (net.Listener, error) {
	return nil, errNotSupported
}

func ClientCreds(conn net.Conn) Creds {
	return Creds{}
}

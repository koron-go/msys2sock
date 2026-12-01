package main

import (
	"errors"
	"io"
	"log"
	"net"

	"github.com/koron-go/msys2sock"
)

func main() {
	ln, err := msys2sock.Listen("tmp/echo.sock")
	if err != nil {
		log.Fatal(err)
	}
	defer ln.Close()
	log.Printf("echo server started")
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("accept failed: %s", err)
		}
		go echo(conn)
	}
}

func echo(conn net.Conn) {
	var creds = conn.(*msys2sock.Conn).ClientCreds()
	log.Printf("accepted: %+v", creds)
	var buffer [1024]byte
	for {
		n, err := conn.Read(buffer[:])
		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Printf("read failed: %s (%+v)", err, creds)
			}
			break
		}
		req := buffer[0:n]
		log.Printf("recv: %q (%+v)", string(req), creds)
		_, err = conn.Write(req)
		if err != nil {
			log.Printf("write failed: %s (%+v)", err, creds)
			break
		}
		log.Printf("send: %q (%+v)", string(req), creds)
	}
}

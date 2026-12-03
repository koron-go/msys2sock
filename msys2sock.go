// Package msys2sock provides pseudo-domain sockets for MSYS2.
package msys2sock

import "encoding/binary"

type Creds struct {
	PID uint32
	UID uint32
	GID uint32
}

func parseCreds(b [12]byte) Creds {
	pid := binary.LittleEndian.Uint32(b[0:4])
	uid := binary.LittleEndian.Uint32(b[4:8])
	gid := binary.LittleEndian.Uint32(b[8:12])
	return Creds{
		PID: pid,
		UID: uid,
		GID: gid,
	}
}

func (creds Creds) bytes() [12]byte {
	var b [12]byte
	binary.LittleEndian.PutUint32(b[0:4], creds.PID)
	binary.LittleEndian.PutUint32(b[4:8], creds.UID)
	binary.LittleEndian.PutUint32(b[8:12], creds.GID)
	return b
}

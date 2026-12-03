package smbprobe

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

// fakeSMB répond en SMB2 (dialecte donné) et, si smb1, accepte NT LM 0.12.
func fakeSMB(t *testing.T, dialect uint16, smb1, signing bool) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				req, err := readNetbios(c)
				if err != nil {
					return
				}
				switch req[0] {
				case 0xfe:
					resp := make([]byte, 64+65)
					copy(resp, []byte{0xfe, 'S', 'M', 'B'})
					binary.LittleEndian.PutUint16(resp[4:], 64)
					binary.LittleEndian.PutUint16(resp[64:], 65)
					sec := uint16(1)
					if signing {
						sec |= 2
					}
					binary.LittleEndian.PutUint16(resp[66:], sec)
					binary.LittleEndian.PutUint16(resp[68:], dialect)
					_, _ = c.Write(netbios(resp))
				case 0xff:
					if !smb1 {
						return // fermeture : SMBv1 désactivé
					}
					resp := make([]byte, 37+34)
					copy(resp, []byte{0xff, 'S', 'M', 'B', 0x72})
					resp[32] = 17
					_, _ = c.Write(netbios(resp))
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

func TestSMB(t *testing.T) {
	addr := fakeSMB(t, 0x0311, false, true)
	h, p, _ := net.SplitHostPort(addr)
	port := 0
	for _, c := range p {
		port = port*10 + int(c-'0')
	}
	i := Probe(context.Background(), h, port, time.Second)
	if !i.Reachable || i.SMB1 || i.MaxDialect != "3.1.1" || !i.SigningRequired || !i.SigningEnabled {
		t.Fatalf("%+v", i)
	}
	addr = fakeSMB(t, 0x0210, true, false)
	_, p, _ = net.SplitHostPort(addr)
	port = 0
	for _, c := range p {
		port = port*10 + int(c-'0')
	}
	i = Probe(context.Background(), h, port, time.Second)
	if !i.SMB1 || i.MaxDialect != "2.1" {
		t.Fatalf("%+v", i)
	}
	if i := Probe(context.Background(), "127.0.0.1", 1, 300*time.Millisecond); i.Reachable || i.Error == "" {
		t.Fatalf("%+v", i)
	}
}

func TestSMB2RequestContexts(t *testing.T) {
	b := SMB2Negotiate()[4:]
	off := binary.LittleEndian.Uint32(b[64+28:])
	if off%8 != 0 || int(off) >= len(b) || binary.LittleEndian.Uint16(b[off:]) != 1 || binary.LittleEndian.Uint16(b[64+32:]) != 2 {
		t.Fatal("contextes de négociation 3.1.1 invalides")
	}
}

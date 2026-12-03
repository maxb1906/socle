// Package smbprobe négocie avec un serveur SMB sans s'authentifier :
// joignabilité, dialecte SMB2/3 le plus élevé, signature exigée, SMBv1
// encore accepté. Lecture seule, aucune session ouverte.
//
// Repris de Presse (casse/presse/internal/scanto, « scan vers dossier ») pour
// être partagé avec l'outil d'accès aux partages du lot Casse et les audits.
package smbprobe

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// Info résume la négociation SMB avec un serveur de fichiers.
type Info struct {
	Host            string `json:"host"`
	Reachable       bool   `json:"reachable"`
	SMB1            bool   `json:"smb1"`                  // le serveur accepte encore SMBv1
	MaxDialect      string `json:"max_dialect,omitempty"` // 2.0.2 … 3.1.1
	SigningEnabled  bool   `json:"signing_enabled"`
	SigningRequired bool   `json:"signing_required"`
	Error           string `json:"error,omitempty"`
}

var dialectNames = map[uint16]string{0x0202: "2.0.2", 0x0210: "2.1", 0x0300: "3.0", 0x0302: "3.0.2", 0x0311: "3.1.1"}

func netbios(payload []byte) []byte {
	h := []byte{0, byte(len(payload) >> 16), byte(len(payload) >> 8), byte(len(payload))}
	return append(h, payload...)
}

func readNetbios(r io.Reader) ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	n := int(h[1])<<16 | int(h[2])<<8 | int(h[3])
	if n > 1<<20 {
		return nil, errors.New("trame SMB trop grande")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}

// SMB1Negotiate construit une requête SMB1 NEGOTIATE ne proposant que « NT LM 0.12 ».
func SMB1Negotiate() []byte {
	var b bytes.Buffer
	b.Write([]byte{0xff, 'S', 'M', 'B', 0x72})
	b.Write(make([]byte, 4))    // status
	b.WriteByte(0x18)           // flags
	b.Write([]byte{0x01, 0xc8}) // flags2 : long names, NT status, unicode
	b.Write(make([]byte, 12))   // PIDHigh, signature, reserved
	b.Write([]byte{0xff, 0xff}) // TID
	b.Write([]byte{0xfe, 0xca}) // PID
	b.Write(make([]byte, 4))    // UID, MID
	b.WriteByte(0)              // WordCount
	d := append([]byte{0x02}, []byte("NT LM 0.12\x00")...)
	_ = binary.Write(&b, binary.LittleEndian, uint16(len(d)))
	b.Write(d)
	return netbios(b.Bytes())
}

// SMB2Negotiate construit une requête SMB2 NEGOTIATE (2.0.2 → 3.1.1, avec
// les contextes obligatoires pour 3.1.1).
func SMB2Negotiate() []byte {
	dialects := []uint16{0x0202, 0x0210, 0x0300, 0x0302, 0x0311}
	hdr := make([]byte, 64)
	copy(hdr, []byte{0xfe, 'S', 'M', 'B'})
	binary.LittleEndian.PutUint16(hdr[4:], 64)
	binary.LittleEndian.PutUint16(hdr[14:], 1) // CreditRequest
	req := make([]byte, 36)
	binary.LittleEndian.PutUint16(req[0:], 36)
	binary.LittleEndian.PutUint16(req[2:], uint16(len(dialects)))
	binary.LittleEndian.PutUint16(req[4:], 1) // signing enabled
	binary.LittleEndian.PutUint32(req[8:], 0x7f)
	_, _ = rand.Read(req[12:28])
	var body bytes.Buffer
	body.Write(req)
	for _, d := range dialects {
		_ = binary.Write(&body, binary.LittleEndian, d)
	}
	for (64+body.Len())%8 != 0 {
		body.WriteByte(0)
	}
	ctxOff := 64 + body.Len()
	// PREAUTH_INTEGRITY_CAPABILITIES : SHA-512 + sel de 32 octets.
	pre := make([]byte, 6+32)
	binary.LittleEndian.PutUint16(pre[0:], 1)
	binary.LittleEndian.PutUint16(pre[2:], 32)
	binary.LittleEndian.PutUint16(pre[4:], 1)
	_, _ = rand.Read(pre[6:])
	writeCtx := func(typ uint16, data []byte) {
		h := make([]byte, 8)
		binary.LittleEndian.PutUint16(h[0:], typ)
		binary.LittleEndian.PutUint16(h[2:], uint16(len(data)))
		body.Write(h)
		body.Write(data)
	}
	writeCtx(1, pre)
	for (64+body.Len())%8 != 0 {
		body.WriteByte(0)
	}
	writeCtx(2, []byte{2, 0, 2, 0, 1, 0}) // ENCRYPTION : AES-128-GCM, AES-128-CCM
	b := body.Bytes()
	binary.LittleEndian.PutUint32(b[28:], uint32(ctxOff))
	binary.LittleEndian.PutUint16(b[32:], 2)
	return netbios(append(hdr, b...))
}

func exchange(ctx context.Context, addr string, timeout time.Duration, req []byte) ([]byte, error) {
	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(timeout))
	if _, err := c.Write(req); err != nil {
		return nil, err
	}
	return readNetbios(c)
}

// Probe négocie avec le serveur de fichiers host (port 445 par défaut).
func Probe(ctx context.Context, host string, port int, timeout time.Duration) Info {
	if port == 0 {
		port = 445
	}
	addr := net.JoinHostPort(host, fmt.Sprint(port))
	info := Info{Host: host}
	resp, err := exchange(ctx, addr, timeout, SMB2Negotiate())
	if err != nil {
		info.Error = err.Error()
	} else {
		info.Reachable = true
		if len(resp) >= 64+6 && bytes.Equal(resp[:4], []byte{0xfe, 'S', 'M', 'B'}) && binary.LittleEndian.Uint32(resp[8:]) == 0 {
			sec := binary.LittleEndian.Uint16(resp[64+2:])
			info.SigningEnabled = sec&0x1 != 0
			info.SigningRequired = sec&0x2 != 0
			info.MaxDialect = dialectNames[binary.LittleEndian.Uint16(resp[64+4:])]
		}
	}
	resp, err = exchange(ctx, addr, timeout, SMB1Negotiate())
	if err == nil {
		info.Reachable = true
		if len(resp) >= 37 && bytes.Equal(resp[:4], []byte{0xff, 'S', 'M', 'B'}) && resp[4] == 0x72 &&
			binary.LittleEndian.Uint32(resp[5:]) == 0 && resp[32] == 17 && binary.LittleEndian.Uint16(resp[33:]) != 0xffff {
			info.SMB1 = true
		}
	}
	if info.Reachable {
		info.Error = ""
	}
	return info
}

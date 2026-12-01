package discovery

import (
	"context"
	"crypto/rand"
	"encoding/xml"
	"fmt"
	"net"
	"strings"
	"time"
)

// WSDDevice est une réponse WS-Discovery (ProbeMatch).
type WSDDevice struct {
	Endpoint string   `json:"endpoint"`
	Types    []string `json:"types"`
	XAddrs   []string `json:"xaddrs"`
	From     string   `json:"from"`
	Printer  bool     `json:"printer"`
	Scanner  bool     `json:"scanner"`
}

func uuid4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// BuildWSDProbe construit un message Probe SOAP-over-UDP.
func BuildWSDProbe(id string) []byte {
	return []byte(`<?xml version="1.0" encoding="utf-8"?>` +
		`<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope" xmlns:wsa="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:wsd="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:wsdp="http://schemas.xmlsoap.org/ws/2006/02/devprof">` +
		`<soap:Header><wsa:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</wsa:To>` +
		`<wsa:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</wsa:Action>` +
		`<wsa:MessageID>urn:uuid:` + id + `</wsa:MessageID></soap:Header>` +
		`<soap:Body><wsd:Probe><wsd:Types>wsdp:Device</wsd:Types></wsd:Probe></soap:Body></soap:Envelope>`)
}

type probeMatches struct {
	Body struct {
		ProbeMatches struct {
			Match []struct {
				EPR struct {
					Address string `xml:"Address"`
				} `xml:"EndpointReference"`
				Types  string `xml:"Types"`
				XAddrs string `xml:"XAddrs"`
			} `xml:"ProbeMatch"`
		} `xml:"ProbeMatches"`
	} `xml:"Body"`
}

// ParseWSDProbeMatches décode une réponse ProbeMatches.
func ParseWSDProbeMatches(b []byte, from string) ([]WSDDevice, error) {
	var pm probeMatches
	if err := xml.Unmarshal(b, &pm); err != nil {
		return nil, err
	}
	var out []WSDDevice
	for _, m := range pm.Body.ProbeMatches.Match {
		d := WSDDevice{Endpoint: strings.TrimSpace(m.EPR.Address), Types: strings.Fields(m.Types), XAddrs: strings.Fields(m.XAddrs), From: from}
		for _, t := range d.Types {
			lt := strings.ToLower(t)
			if strings.Contains(lt, "print") {
				d.Printer = true
			}
			if strings.Contains(lt, "scan") {
				d.Scanner = true
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// ProbeWSD envoie une sonde WS-Discovery multicast et collecte les réponses.
func ProbeWSD(ctx context.Context, wait time.Duration) ([]WSDDevice, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	dst := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 3702}
	if _, err := conn.WriteToUDP(BuildWSDProbe(uuid4()), dst); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetReadDeadline(deadline)
	seen := map[string]bool{}
	var out []WSDDevice
	buf := make([]byte, 65535)
	for {
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		devs, err := ParseWSDProbeMatches(buf[:n], src.IP.String())
		if err != nil {
			continue
		}
		for _, d := range devs {
			if !seen[d.Endpoint] {
				seen[d.Endpoint] = true
				out = append(out, d)
			}
		}
	}
	return out, nil
}

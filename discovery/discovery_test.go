package discovery

import "testing"

func TestParseTargets(t *testing.T) {
	got, err := ParseTargets("10.0.0.0/30, 10.0.1.10-12 imprimante-1")
	if err != nil || len(got) != 6 || got[0] != "10.0.0.1" || got[5] != "imprimante-1" {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := ParseTargets("10.0.0.0/16"); err == nil {
		t.Fatal("/16 accepté")
	}
}

func TestVendor(t *testing.T) {
	if Vendor("00:00:01:aa:bb:cc") == "" || OUIDate() == "" {
		t.Fatal("base OUI vide")
	}
}

func TestWSDParse(t *testing.T) {
	x := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing"><s:Body><d:ProbeMatches><d:ProbeMatch><a:EndpointReference><a:Address>urn:uuid:1</a:Address></a:EndpointReference><d:Types>wsdp:Device wprt:PrintDeviceType</d:Types><d:XAddrs>http://10.0.0.5:3911/</d:XAddrs></d:ProbeMatch></d:ProbeMatches></s:Body></s:Envelope>`
	d, err := ParseWSDProbeMatches([]byte(x), "10.0.0.5")
	if err != nil || len(d) != 1 || !d[0].Printer || d[0].XAddrs[0] != "http://10.0.0.5:3911/" {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestMDNSQuery(t *testing.T) {
	if q, err := BuildMDNSQuery(PrinterServices); err != nil || len(q) < 20 {
		t.Fatal(err)
	}
}

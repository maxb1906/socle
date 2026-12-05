package drawio

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	var b bytes.Buffer
	g := Graph{Title: "Site <A&B>", Groups: []Group{{ID: "lan", Label: "192.168.1.0/24"}},
		Nodes: []Node{{ID: "sw", Label: "sw-core", Kind: Switch}, {ID: "gw", Label: "box", Kind: Gateway, Group: "lan"}, {ID: "nas", Label: "nas-01\n192.168.1.20", Group: "lan"}},
		Edges: []Edge{{From: "sw", To: "nas", Label: "Gi1/0/24"}, {From: "sw", To: "absent"}}}
	if err := Write(&b, g); err != nil {
		t.Fatal(err)
	}
	var v struct {
		Diagram struct {
			Name  string `xml:"name,attr"`
			Cells []struct {
				ID     string `xml:"id,attr"`
				Edge   string `xml:"edge,attr"`
				Parent string `xml:"parent,attr"`
				Value  string `xml:"value,attr"`
			} `xml:"mxGraphModel>root>mxCell"`
		} `xml:"diagram"`
	}
	if err := xml.Unmarshal(b.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.Diagram.Name != "Site <A&B>" || len(v.Diagram.Cells) != 7 { // 0, 1, sw, groupe, gw, nas, 1 lien
		t.Fatalf("%+v", v.Diagram)
	}
	edges := 0
	for _, c := range v.Diagram.Cells {
		if c.Edge == "1" {
			edges++
		}
	}
	if edges != 1 || !strings.Contains(b.String(), "mxgraph.cisco.switches") {
		t.Fatal(b.String())
	}
}

// Package drawio écrit un schéma réseau au format diagrams.net (.drawio,
// XML non compressé) : groupes (sous-réseaux), nœuds (passerelle, switch,
// appareil) et liens (LLDP/CDP). Disposition en grille, retouchable dans
// diagrams.net. Format partagé avec Épure.
package drawio

import (
	"encoding/xml"
	"fmt"
	"io"
	"sort"
)

// Kinds de nœuds.
const (
	Gateway = "gateway"
	Switch  = "switch"
	Device  = "device"
	Cloud   = "cloud"
)

// Node est un équipement.
type Node struct {
	ID    string
	Label string
	Kind  string
	Group string // identifiant du groupe ("" : hors groupe)
}

// Edge est un lien.
type Edge struct {
	From, To string
	Label    string
}

// Group est un cadre (sous-réseau, site).
type Group struct {
	ID    string
	Label string
}

// Graph est un schéma.
type Graph struct {
	Title  string
	Groups []Group
	Nodes  []Node
	Edges  []Edge
}

var styles = map[string]string{
	Gateway: "shape=mxgraph.cisco.routers.router;html=1;fillColor=#036897;strokeColor=#ffffff;verticalLabelPosition=bottom;verticalAlign=top;",
	Switch:  "shape=mxgraph.cisco.switches.workgroup_switch;html=1;fillColor=#036897;strokeColor=#ffffff;verticalLabelPosition=bottom;verticalAlign=top;",
	Device:  "rounded=1;whiteSpace=wrap;html=1;fillColor=#f5f5f5;strokeColor=#666666;fontSize=10;",
	Cloud:   "ellipse;shape=cloud;whiteSpace=wrap;html=1;",
}

type cell struct {
	XMLName  xml.Name `xml:"mxCell"`
	ID       string   `xml:"id,attr"`
	Value    string   `xml:"value,attr,omitempty"`
	Style    string   `xml:"style,attr,omitempty"`
	Parent   string   `xml:"parent,attr,omitempty"`
	Vertex   string   `xml:"vertex,attr,omitempty"`
	Edge     string   `xml:"edge,attr,omitempty"`
	Source   string   `xml:"source,attr,omitempty"`
	Target   string   `xml:"target,attr,omitempty"`
	Geometry *geom    `xml:"mxGeometry"`
}

type geom struct {
	X        int    `xml:"x,attr,omitempty"`
	Y        int    `xml:"y,attr,omitempty"`
	W        int    `xml:"width,attr,omitempty"`
	H        int    `xml:"height,attr,omitempty"`
	Relative string `xml:"relative,attr,omitempty"`
	As       string `xml:"as,attr"`
}

const cols = 6

// Write écrit le schéma.
func Write(w io.Writer, g Graph) error {
	cells := []cell{{ID: "0"}, {ID: "1", Parent: "0"}}
	ids := map[string]string{}
	n := 0
	id := func(k string) string {
		if v, ok := ids[k]; ok {
			return v
		}
		n++
		ids[k] = fmt.Sprintf("c%d", n)
		return ids[k]
	}
	byGroup := map[string][]Node{}
	for _, nd := range g.Nodes {
		byGroup[nd.Group] = append(byGroup[nd.Group], nd)
	}
	place := func(nodes []Node, parent string, y0 int) int {
		sort.SliceStable(nodes, func(i, j int) bool { return rank(nodes[i].Kind) < rank(nodes[j].Kind) })
		for i, nd := range nodes {
			wd, ht := 120, 50
			if nd.Kind == Gateway || nd.Kind == Switch {
				wd, ht = 80, 50
			}
			style := styles[nd.Kind]
			if style == "" {
				style = styles[Device]
			}
			cells = append(cells, cell{ID: id("n:" + nd.ID), Value: nd.Label, Style: style, Parent: parent, Vertex: "1",
				Geometry: &geom{X: 20 + (i%cols)*160, Y: y0 + (i/cols)*110, W: wd, H: ht, As: "geometry"}})
		}
		return y0 + ((len(nodes)+cols-1)/cols)*110
	}
	y := place(byGroup[""], "1", 20)
	for _, gr := range g.Groups {
		nodes := byGroup[gr.ID]
		rows := (len(nodes) + cols - 1) / cols
		if rows == 0 {
			rows = 1
		}
		gid := id("g:" + gr.ID)
		cells = append(cells, cell{ID: gid, Value: gr.Label, Style: "swimlane;whiteSpace=wrap;html=1;startSize=25;fillColor=#dae8fc;strokeColor=#6c8ebf;", Parent: "1", Vertex: "1",
			Geometry: &geom{X: 20, Y: y + 20, W: cols*160 + 20, H: 45 + rows*110, As: "geometry"}})
		place(nodes, gid, 40)
		y += 65 + rows*110
	}
	for _, e := range g.Edges {
		s, okS := ids["n:"+e.From]
		t, okT := ids["n:"+e.To]
		if !okS || !okT {
			continue
		}
		cells = append(cells, cell{ID: id(fmt.Sprintf("e:%s>%s:%s", e.From, e.To, e.Label)), Value: e.Label, Style: "endArrow=none;html=1;fontSize=9;", Parent: "1", Edge: "1",
			Source: s, Target: t, Geometry: &geom{Relative: "1", As: "geometry"}})
	}
	type root struct {
		XMLName xml.Name `xml:"root"`
		Cells   []cell
	}
	type model struct {
		XMLName xml.Name `xml:"mxGraphModel"`
		Root    root
	}
	type diagram struct {
		XMLName xml.Name `xml:"diagram"`
		ID      string   `xml:"id,attr"`
		Name    string   `xml:"name,attr"`
		Model   model
	}
	type mxfile struct {
		XMLName xml.Name `xml:"mxfile"`
		Host    string   `xml:"host,attr"`
		Diagram diagram
	}
	f := mxfile{Host: "Arpent", Diagram: diagram{ID: "arpent", Name: g.Title, Model: model{Root: root{Cells: cells}}}}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", " ")
	return enc.Encode(f)
}

func rank(k string) int {
	switch k {
	case Gateway:
		return 0
	case Switch:
		return 1
	}
	return 2
}

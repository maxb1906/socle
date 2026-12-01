package discovery

// ARPEntry associe une IPv4 à une adresse MAC (cache ARP du poste).
type ARPEntry struct {
	IP     string `json:"ip"`
	MAC    string `json:"mac"`
	Vendor string `json:"vendor,omitempty"`
}

// ARPTable renvoie le cache ARP indexé par IP, constructeurs résolus.
func ARPTable() (map[string]ARPEntry, error) {
	entries, err := arpTable()
	if err != nil {
		return nil, err
	}
	m := map[string]ARPEntry{}
	for _, e := range entries {
		e.Vendor = Vendor(e.MAC)
		m[e.IP] = e
	}
	return m, nil
}

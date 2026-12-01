// Package winutil regroupe les accès Windows partagés par les outils :
// registre, journaux d'événements (wevtapi), WMI/CIM, informations du poste,
// privilèges, élévation UAC, exécution de commandes sans fenêtre, version des
// fichiers, clichés VSS.
//
// Chaque accès est exposé par une interface ou une fonction dont
// l'implémentation Windows est dans un fichier *_windows.go ; sous les autres
// systèmes, les fonctions renvoient ErrNotWindows, et les tests utilisent les
// faux (MemRegistry, FakeEvents…).
package winutil

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// ErrNotWindows est renvoyée par les accès système hors Windows.
var ErrNotWindows = errors.New("disponible uniquement sous Windows")

// ErrNotFound signale une clé ou une valeur de registre absente.
var ErrNotFound = errors.New("introuvable")

// Root est une ruche racine du registre.
type Root int

const (
	HKLM Root = iota
	HKCU
	HKU
	HKCR
	HKCC
)

var rootNames = []struct {
	r     Root
	long  string
	short string
}{
	{HKLM, "HKEY_LOCAL_MACHINE", "HKLM"},
	{HKCU, "HKEY_CURRENT_USER", "HKCU"},
	{HKU, "HKEY_USERS", "HKU"},
	{HKCR, "HKEY_CLASSES_ROOT", "HKCR"},
	{HKCC, "HKEY_CURRENT_CONFIG", "HKCC"},
}

// String renvoie le nom long (HKEY_LOCAL_MACHINE).
func (r Root) String() string {
	for _, n := range rootNames {
		if n.r == r {
			return n.long
		}
	}
	return fmt.Sprintf("Root(%d)", int(r))
}

// Short renvoie le nom court (HKLM).
func (r Root) Short() string {
	for _, n := range rootNames {
		if n.r == r {
			return n.short
		}
	}
	return r.String()
}

// SplitKey découpe « HKLM\SOFTWARE\X » ou « HKEY_LOCAL_MACHINE\SOFTWARE\X »
// en ruche et chemin.
func SplitKey(full string) (Root, string, error) {
	full = strings.Trim(strings.ReplaceAll(full, "/", `\`), `\`)
	head, rest, _ := strings.Cut(full, `\`)
	for _, n := range rootNames {
		if strings.EqualFold(head, n.long) || strings.EqualFold(head, n.short) {
			return n.r, rest, nil
		}
	}
	return 0, "", fmt.Errorf("ruche inconnue dans %q", full)
}

// ValueType est le type d'une valeur de registre (constantes REG_*).
type ValueType uint32

const (
	RegNone     ValueType = 0
	RegSZ       ValueType = 1
	RegExpandSZ ValueType = 2
	RegBinary   ValueType = 3
	RegDWORD    ValueType = 4
	RegMultiSZ  ValueType = 7
	RegQWORD    ValueType = 11
)

// Value est une valeur de registre. Selon Type, Str, Strs, Int ou Bin est
// renseigné ; pour un type non géré, Bin contient les octets bruts.
type Value struct {
	Name string
	Type ValueType
	Str  string
	Strs []string
	Int  uint64
	Bin  []byte
}

// String rend la valeur sous forme lisible.
func (v Value) String() string {
	switch v.Type {
	case RegSZ, RegExpandSZ:
		return v.Str
	case RegMultiSZ:
		return strings.Join(v.Strs, "; ")
	case RegDWORD, RegQWORD:
		return fmt.Sprint(v.Int)
	}
	return fmt.Sprintf("%x", v.Bin)
}

// SZ construit une valeur chaîne.
func SZ(name, s string) Value { return Value{Name: name, Type: RegSZ, Str: s} }

// DWORD construit une valeur entière 32 bits.
func DWORD(name string, n uint32) Value { return Value{Name: name, Type: RegDWORD, Int: uint64(n)} }

// Registry est l'accès au registre (système ou faux en mémoire).
type Registry interface {
	Subkeys(root Root, path string) ([]string, error)
	Values(root Root, path string) ([]Value, error)
	Get(root Root, path, name string) (Value, error)
	Exists(root Root, path string) bool
	CreateKey(root Root, path string) error
	Set(root Root, path string, v Value) error
	DeleteValue(root Root, path, name string) error
	DeleteTree(root Root, path string) error
}

// GetString lit une valeur chaîne (vide et false si absente).
func GetString(r Registry, root Root, path, name string) (string, bool) {
	v, err := r.Get(root, path, name)
	if err != nil {
		return "", false
	}
	switch v.Type {
	case RegSZ, RegExpandSZ:
		return v.Str, true
	case RegMultiSZ:
		return strings.Join(v.Strs, "\n"), true
	case RegDWORD, RegQWORD:
		return fmt.Sprint(v.Int), true
	}
	return "", false
}

// GetInt lit une valeur entière (0 et false si absente).
func GetInt(r Registry, root Root, path, name string) (uint64, bool) {
	v, err := r.Get(root, path, name)
	if err != nil || (v.Type != RegDWORD && v.Type != RegQWORD) {
		return 0, false
	}
	return v.Int, true
}

// MemRegistry est un registre en mémoire (tests, simulations). Les noms de
// clés et de valeurs sont insensibles à la casse, comme sous Windows.
type MemRegistry struct {
	mu   sync.Mutex
	keys map[string]*memKey // chemin complet en minuscules → clé
}

type memKey struct {
	name   string
	values map[string]Value // nom en minuscules
}

// NewMemRegistry crée un registre vide.
func NewMemRegistry() *MemRegistry {
	return &MemRegistry{keys: map[string]*memKey{}}
}

func memPath(root Root, path string) string {
	p := strings.Trim(path, `\`)
	if p == "" {
		return strings.ToLower(root.Short())
	}
	return strings.ToLower(root.Short() + `\` + p)
}

func (m *MemRegistry) ensure(root Root, path string) *memKey {
	parts := strings.Split(strings.Trim(path, `\`), `\`)
	cur := ""
	var k *memKey
	for i := -1; i < len(parts); i++ {
		if i >= 0 {
			if parts[i] == "" {
				continue
			}
			if cur == "" {
				cur = parts[i]
			} else {
				cur += `\` + parts[i]
			}
		}
		lp := memPath(root, cur)
		k = m.keys[lp]
		if k == nil {
			name := root.Short()
			if i >= 0 {
				name = parts[i]
			}
			k = &memKey{name: name, values: map[string]Value{}}
			m.keys[lp] = k
		}
	}
	return k
}

// Subkeys liste les sous-clés directes.
func (m *MemRegistry) Subkeys(root Root, path string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	base := memPath(root, path)
	if _, ok := m.keys[base]; !ok {
		return nil, ErrNotFound
	}
	var out []string
	for p, k := range m.keys {
		if strings.HasPrefix(p, base+`\`) && !strings.Contains(p[len(base)+1:], `\`) {
			out = append(out, k.name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Values liste les valeurs d'une clé.
func (m *MemRegistry) Values(root Root, path string) ([]Value, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k, ok := m.keys[memPath(root, path)]
	if !ok {
		return nil, ErrNotFound
	}
	out := make([]Value, 0, len(k.values))
	for _, v := range k.values {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// Get lit une valeur.
func (m *MemRegistry) Get(root Root, path, name string) (Value, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k, ok := m.keys[memPath(root, path)]
	if !ok {
		return Value{}, ErrNotFound
	}
	v, ok := k.values[strings.ToLower(name)]
	if !ok {
		return Value{}, ErrNotFound
	}
	return v, nil
}

// Exists indique si la clé existe.
func (m *MemRegistry) Exists(root Root, path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.keys[memPath(root, path)]
	return ok
}

// CreateKey crée une clé et ses parents.
func (m *MemRegistry) CreateKey(root Root, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensure(root, path)
	return nil
}

// Set écrit une valeur (la clé est créée si besoin).
func (m *MemRegistry) Set(root Root, path string, v Value) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := m.ensure(root, path)
	k.values[strings.ToLower(v.Name)] = v
	return nil
}

// DeleteValue supprime une valeur.
func (m *MemRegistry) DeleteValue(root Root, path, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k, ok := m.keys[memPath(root, path)]
	if !ok {
		return ErrNotFound
	}
	if _, ok := k.values[strings.ToLower(name)]; !ok {
		return ErrNotFound
	}
	delete(k.values, strings.ToLower(name))
	return nil
}

// DeleteTree supprime une clé et toutes ses sous-clés.
func (m *MemRegistry) DeleteTree(root Root, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	base := memPath(root, path)
	if _, ok := m.keys[base]; !ok {
		return ErrNotFound
	}
	for p := range m.keys {
		if p == base || strings.HasPrefix(p, base+`\`) {
			delete(m.keys, p)
		}
	}
	return nil
}

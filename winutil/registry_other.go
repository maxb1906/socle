//go:build !windows

package winutil

// SystemRegistry renvoie, hors Windows, un registre qui refuse tout accès
// (ErrNotWindows) : les collecteurs le signalent comme « non disponible ».
func SystemRegistry() Registry { return noRegistry{} }

type noRegistry struct{}

func (noRegistry) Subkeys(Root, string) ([]string, error)  { return nil, ErrNotWindows }
func (noRegistry) Values(Root, string) ([]Value, error)    { return nil, ErrNotWindows }
func (noRegistry) Get(Root, string, string) (Value, error) { return Value{}, ErrNotWindows }
func (noRegistry) Exists(Root, string) bool                { return false }
func (noRegistry) CreateKey(Root, string) error            { return ErrNotWindows }
func (noRegistry) Set(Root, string, Value) error           { return ErrNotWindows }
func (noRegistry) DeleteValue(Root, string, string) error  { return ErrNotWindows }
func (noRegistry) DeleteTree(Root, string) error           { return ErrNotWindows }

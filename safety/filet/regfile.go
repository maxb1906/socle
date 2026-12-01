package filet

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/maxb1906/socle/v2/winutil"
)

const regHeader = "Windows Registry Editor Version 5.00"

// ExportReg exporte une clé et ses sous-clés au format .reg de Regedit
// (UTF-16 LE avec BOM), réimportable par « reg import » ou ImportReg.
func ExportReg(reg winutil.Registry, root winutil.Root, path string) ([]byte, error) {
	return ExportRegKeys(reg, KeyRef{Root: root, Path: path})
}

// KeyRef désigne une clé de registre.
type KeyRef struct {
	Root winutil.Root
	Path string
}

// String rend « HKEY_LOCAL_MACHINE\… ».
func (k KeyRef) String() string { return k.Root.String() + `\` + strings.Trim(k.Path, `\`) }

// ExportRegKeys exporte plusieurs clés dans un même fichier .reg.
func ExportRegKeys(reg winutil.Registry, keys ...KeyRef) ([]byte, error) {
	var b strings.Builder
	b.WriteString(regHeader + "\r\n\r\n")
	for _, k := range keys {
		if err := exportKey(&b, reg, k.Root, strings.Trim(k.Path, `\`)); err != nil {
			return nil, err
		}
	}
	return encodeUTF16(b.String()), nil
}

// ExportRegText est ExportReg sans conversion UTF-16 (tests, affichage).
func ExportRegText(reg winutil.Registry, root winutil.Root, path string) (string, error) {
	var b strings.Builder
	b.WriteString(regHeader + "\r\n\r\n")
	err := exportKey(&b, reg, root, strings.Trim(path, `\`))
	return b.String(), err
}

func exportKey(b *strings.Builder, reg winutil.Registry, root winutil.Root, path string) error {
	values, err := reg.Values(root, path)
	if err != nil {
		return fmt.Errorf("%s\\%s : %w", root, path, err)
	}
	fmt.Fprintf(b, "[%s\\%s]\r\n", root, path)
	for _, v := range values {
		b.WriteString(formatValue(v))
		b.WriteString("\r\n")
	}
	b.WriteString("\r\n")
	subs, err := reg.Subkeys(root, path)
	if err != nil {
		return err
	}
	for _, s := range subs {
		if err := exportKey(b, reg, root, path+`\`+s); err != nil {
			return err
		}
	}
	return nil
}

func quoteReg(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

func hexBytes(b []byte) string {
	parts := make([]string, len(b))
	for i, c := range b {
		parts[i] = fmt.Sprintf("%02x", c)
	}
	return strings.Join(parts, ",")
}

func utf16z(strs ...string) []byte {
	var out []byte
	for _, s := range strs {
		for _, u := range utf16.Encode([]rune(s)) {
			out = binary.LittleEndian.AppendUint16(out, u)
		}
		out = append(out, 0, 0)
	}
	return out
}

func formatValue(v winutil.Value) string {
	name := "@"
	if v.Name != "" {
		name = quoteReg(v.Name)
	}
	switch v.Type {
	case winutil.RegSZ:
		return name + "=" + quoteReg(v.Str)
	case winutil.RegDWORD:
		return fmt.Sprintf("%s=dword:%08x", name, uint32(v.Int))
	case winutil.RegQWORD:
		return name + "=hex(b):" + hexBytes(binary.LittleEndian.AppendUint64(nil, v.Int))
	case winutil.RegBinary:
		return name + "=hex:" + hexBytes(v.Bin)
	case winutil.RegExpandSZ:
		return name + "=hex(2):" + hexBytes(utf16z(v.Str))
	case winutil.RegMultiSZ:
		return name + "=hex(7):" + hexBytes(append(utf16z(v.Strs...), 0, 0))
	}
	return fmt.Sprintf("%s=hex(%x):%s", name, uint32(v.Type), hexBytes(v.Bin))
}

func encodeUTF16(s string) []byte {
	out := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

func decodeRegFile(data []byte) string {
	if len(data) >= 2 && data[0] == 0xff && data[1] == 0xfe {
		data = data[2:]
		u := make([]uint16, len(data)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(data[2*i:])
		}
		return string(utf16.Decode(u))
	}
	return string(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
}

// RegOp est une opération d'un fichier .reg.
type RegOp struct {
	Root      winutil.Root
	Path      string
	DeleteKey bool
	Values    []winutil.Value
	Deletes   []string // valeurs à supprimer ("nom"=-)
}

// ParseReg analyse un fichier .reg (UTF-16 avec BOM ou UTF-8, version 5.00
// ou REGEDIT4), lignes de continuation comprises.
func ParseReg(data []byte) ([]RegOp, error) {
	text := strings.ReplaceAll(decodeRegFile(data), "\r\n", "\n")
	raw := strings.Split(text, "\n")
	var lines []string
	for i := 0; i < len(raw); i++ {
		l := strings.TrimRight(raw[i], " \t")
		if isHexStart(l) {
			for strings.HasSuffix(l, `\`) && i+1 < len(raw) {
				i++
				l = strings.TrimSuffix(l, `\`) + strings.TrimSpace(raw[i])
			}
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 || (!strings.HasPrefix(lines[0], regHeader) && !strings.HasPrefix(lines[0], "REGEDIT4")) {
		return nil, fmt.Errorf("en-tête .reg invalide")
	}
	var ops []RegOp
	var cur *RegOp
	for n, l := range lines[1:] {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, ";") {
			continue
		}
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			inner := t[1 : len(t)-1]
			del := strings.HasPrefix(inner, "-")
			root, path, err := winutil.SplitKey(strings.TrimPrefix(inner, "-"))
			if err != nil {
				return nil, fmt.Errorf("ligne %d : %w", n+2, err)
			}
			ops = append(ops, RegOp{Root: root, Path: path, DeleteKey: del})
			cur = &ops[len(ops)-1]
			continue
		}
		if cur == nil {
			return nil, fmt.Errorf("ligne %d : valeur hors clé", n+2)
		}
		name, rest, err := splitNameValue(t)
		if err != nil {
			return nil, fmt.Errorf("ligne %d : %w", n+2, err)
		}
		if rest == "-" {
			cur.Deletes = append(cur.Deletes, name)
			continue
		}
		v, err := parseValue(name, rest)
		if err != nil {
			return nil, fmt.Errorf("ligne %d : %w", n+2, err)
		}
		cur.Values = append(cur.Values, v)
	}
	return ops, nil
}

// isHexStart indique une valeur hex, seule à pouvoir continuer sur
// plusieurs lignes (« \ » final).
func isHexStart(l string) bool {
	_, rest, err := splitNameValue(strings.TrimSpace(l))
	return err == nil && strings.HasPrefix(rest, "hex")
}

func splitNameValue(t string) (string, string, error) {
	if strings.HasPrefix(t, "@=") {
		return "", t[2:], nil
	}
	if !strings.HasPrefix(t, `"`) {
		return "", "", fmt.Errorf("nom de valeur attendu")
	}
	var name strings.Builder
	for i := 1; i < len(t); i++ {
		c := t[i]
		if c == '\\' && i+1 < len(t) {
			name.WriteByte(t[i+1])
			i++
			continue
		}
		if c == '"' {
			rest := t[i+1:]
			if !strings.HasPrefix(rest, "=") {
				return "", "", fmt.Errorf("« = » attendu")
			}
			return name.String(), rest[1:], nil
		}
		name.WriteByte(c)
	}
	return "", "", fmt.Errorf("guillemet fermant manquant")
}

func parseHex(s string) ([]byte, error) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), "\t", "")
	if s == "" {
		return nil, nil
	}
	return hex.DecodeString(strings.ReplaceAll(s, ",", ""))
}

func fromUTF16(b []byte) []string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	var out []string
	start := 0
	for i, c := range u {
		if c == 0 {
			out = append(out, string(utf16.Decode(u[start:i])))
			start = i + 1
		}
	}
	if start < len(u) {
		out = append(out, string(utf16.Decode(u[start:])))
	}
	return out
}

func parseValue(name, rest string) (winutil.Value, error) {
	v := winutil.Value{Name: name}
	switch {
	case strings.HasPrefix(rest, `"`):
		inner, _, err := splitNameValue(rest + "=")
		if err != nil {
			return v, err
		}
		v.Type, v.Str = winutil.RegSZ, inner
	case strings.HasPrefix(rest, "dword:"):
		n, err := strconv.ParseUint(rest[6:], 16, 32)
		if err != nil {
			return v, err
		}
		v.Type, v.Int = winutil.RegDWORD, n
	case strings.HasPrefix(rest, "hex:"):
		b, err := parseHex(rest[4:])
		if err != nil {
			return v, err
		}
		v.Type, v.Bin = winutil.RegBinary, b
	case strings.HasPrefix(rest, "hex("):
		end := strings.Index(rest, "):")
		if end < 0 {
			return v, fmt.Errorf("type hex invalide")
		}
		t, err := strconv.ParseUint(rest[4:end], 16, 32)
		if err != nil {
			return v, err
		}
		b, err := parseHex(rest[end+2:])
		if err != nil {
			return v, err
		}
		v.Type = winutil.ValueType(t)
		switch v.Type {
		case winutil.RegExpandSZ, winutil.RegSZ:
			strs := fromUTF16(b)
			if len(strs) > 0 {
				v.Str = strs[0]
			}
		case winutil.RegMultiSZ:
			for _, s := range fromUTF16(b) {
				if s != "" {
					v.Strs = append(v.Strs, s)
				}
			}
		case winutil.RegQWORD:
			if len(b) == 8 {
				v.Int = binary.LittleEndian.Uint64(b)
			}
		case winutil.RegDWORD:
			if len(b) == 4 {
				v.Int = uint64(binary.LittleEndian.Uint32(b))
			}
		default:
			v.Bin = b
		}
	default:
		return v, fmt.Errorf("valeur non reconnue : %s", rest)
	}
	return v, nil
}

// ImportReg applique un fichier .reg au registre.
func ImportReg(reg winutil.Registry, data []byte) error {
	ops, err := ParseReg(data)
	if err != nil {
		return err
	}
	for _, op := range ops {
		if op.DeleteKey {
			if err := reg.DeleteTree(op.Root, op.Path); err != nil && !errors.Is(err, winutil.ErrNotFound) {
				return err
			}
			continue
		}
		if err := reg.CreateKey(op.Root, op.Path); err != nil {
			return err
		}
		for _, v := range op.Values {
			if err := reg.Set(op.Root, op.Path, v); err != nil {
				return err
			}
		}
		for _, d := range op.Deletes {
			if err := reg.DeleteValue(op.Root, op.Path, d); err != nil && !errors.Is(err, winutil.ErrNotFound) {
				return err
			}
		}
	}
	return nil
}

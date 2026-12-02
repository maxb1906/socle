// Simulateur du script de session distante (session.ps1) pour les tests de
// Géomètre sur la devbox : même protocole (commandes JSON sur l'entrée
// standard, réponses « @@G », événements « @@T », « @@EXIT »), la « machine
// distante » étant un dossier local (-RemoteRoot). Cibles spéciales :
// « unreachable » (port WinRM fermé), « denied » (accès refusé).
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var out = bufio.NewWriter(os.Stdout)

func send(op string, v map[string]any) {
	if v == nil {
		v = map[string]any{}
	}
	v["op"] = op
	b, _ := json.Marshal(v)
	fmt.Fprintln(out, "@@G "+string(b))
	out.Flush()
}

func main() {
	args := map[string]string{}
	flags := map[string]bool{}
	a := os.Args[2:] // os.Args[1] : chemin du script
	for i := 0; i < len(a); i++ {
		if strings.HasPrefix(a[i], "-") && i+1 < len(a) && !strings.HasPrefix(a[i+1], "-") {
			args[a[i]] = a[i+1]
			i++
		} else {
			flags[a[i]] = true
		}
	}
	host, root := args["-Computer"], args["-RemoteRoot"]
	run := filepath.Join(root, "run-"+args["-RunId"])
	send("ready", map[string]any{"ok": true, "ps": "fake"})
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 8<<20)
	for in.Scan() {
		var c map[string]any
		if json.Unmarshal(in.Bytes(), &c) != nil {
			continue
		}
		str := func(k string) string { s, _ := c[k].(string); return s }
		switch str("op") {
		case "cred":
			send("cred", map[string]any{"ok": true})
		case "preflight":
			r := map[string]any{"host": host, "ok": true, "admin": true, "os": "Windows Server 2022 (simulé)", "arch": runtime.GOARCH,
				"transport": "https", "auth": "kerberos", "free_mb": 40000}
			switch host {
			case "unreachable":
				r["ok"], r["checks"] = false, []any{map[string]any{"id": "port", "ok": false, "key": "preflight.port.closed"}}
			case "denied":
				r["ok"], r["checks"] = false, []any{map[string]any{"id": "auth", "ok": false, "key": "preflight.auth.denied", "detail": "Access is denied"}}
			default:
				r["checks"] = []any{map[string]any{"id": "port", "ok": true, "key": "preflight.port.https"}}
			}
			send("preflight", r)
		case "push":
			dst := filepath.Join(run, filepath.FromSlash(str("dst")))
			for _, d := range []string{"bin", "out", "data", "params"} {
				_ = os.MkdirAll(filepath.Join(run, d), 0o755)
			}
			if err := copyFile(str("src"), dst); err != nil {
				send("pushed", map[string]any{"ok": false, "key": "job.err.push", "detail": err.Error()})
				continue
			}
			_ = os.Chmod(dst, 0o755)
			sum := hash(dst)
			if sum != str("sha256") {
				send("pushed", map[string]any{"ok": false, "key": "job.err.push_hash", "detail": sum})
				continue
			}
			send("pushed", map[string]any{"ok": true, "path": dst, "sha256": sum, "at": time.Now().UTC().Format(time.RFC3339)})
		case "run":
			key, tool := str("key"), str("tool")
			params := ""
			if p := str("params"); p != "" {
				params = filepath.Join(run, "params", key+".json")
				_ = os.WriteFile(params, []byte(p), 0o600)
			}
			var argv []string
			for _, x := range c["args"].([]any) {
				s := x.(string)
				if s == "{{params}}" {
					s = params
				}
				argv = append(argv, s)
			}
			o, d := filepath.Join(run, "out", key), filepath.Join(run, "data", tool)
			argv = append(argv, "--out", o, "--data", d)
			send("started", map[string]any{"ok": true, "out": o})
			cmd := exec.Command(filepath.Join(run, filepath.FromSlash(str("exe"))), argv...)
			stdout, _ := cmd.StdoutPipe()
			code := 3
			if err := cmd.Start(); err == nil {
				// Comme le vrai script (arrêt des outils lancés depuis le dossier
				// de travail), l'abandon retrouve le processus par ce fichier.
				_ = os.WriteFile(filepath.Join(run, "pid"), []byte(fmt.Sprint(cmd.Process.Pid)), 0o644)
				sc := bufio.NewScanner(stdout)
				for sc.Scan() {
					fmt.Fprintln(out, "@@T "+sc.Text())
					out.Flush()
				}
				err = cmd.Wait()
				code = cmd.ProcessState.ExitCode()
			}
			fmt.Fprintf(out, "@@EXIT %d\n", code)
			out.Flush()
			send("ran", map[string]any{"ok": true})
		case "fetch":
			src := filepath.Join(run, "out", str("key"))
			err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
				if err != nil || info.IsDir() {
					return err
				}
				rel, _ := filepath.Rel(src, p)
				return copyFile(p, filepath.Join(str("dst"), rel))
			})
			if err != nil {
				send("fetched", map[string]any{"ok": false, "key": "job.err.fetch", "detail": err.Error()})
				continue
			}
			send("fetched", map[string]any{"ok": true})
		case "cleanup", "abort":
			if str("op") == "abort" {
				if b, err := os.ReadFile(filepath.Join(run, "pid")); err == nil {
					var pid int
					fmt.Sscan(string(b), &pid)
					if p, err := os.FindProcess(pid); err == nil {
						_ = p.Kill()
						_, _ = p.Wait()
					}
					time.Sleep(500 * time.Millisecond)
				}
			}
			if !flags["-KeepRemote"] {
				_ = os.RemoveAll(run)
			}
			send("cleaned", map[string]any{"ok": true, "removed": !flags["-KeepRemote"]})
			return
		}
	}
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	o, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(o, in); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}

func hash(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

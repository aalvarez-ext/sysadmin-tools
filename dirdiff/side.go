package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// entry describe un archivo o enlace simbólico dentro de un lado de la comparación.
type entry struct {
	size    int64
	symlink bool
	link    string // destino si es enlace simbólico
}

// Side es un lado de la comparación: una ruta local o una ruta en un servidor por SSH.
// rel == "" designa el propio archivo raíz (cuando se comparan dos archivos sueltos).
type Side interface {
	Remote() bool
	Stat() (isDir bool, size int64, err error)
	List(excludes []string, warns *[]string) (map[string]entry, error)
	Hash(rels []string) (map[string]string, error)
	Read(rel string, limit int64) ([]byte, error)
}

// Sintaxis scp: [usuario@]host:/ruta. El host exige ≥2 caracteres para no confundirlo con
// una unidad de Windows (C:\...), y no puede empezar por "-" (evita inyectar opciones a ssh).
var remoteRe = regexp.MustCompile(`^(?:([A-Za-z0-9_][A-Za-z0-9._-]*)@)?([A-Za-z0-9][A-Za-z0-9._-]+):(.*)$`)

// parseRemote devuelve (destino ssh, ruta) si spec es una ruta remota.
func parseRemote(spec string) (target, p string, ok bool) {
	m := remoteRe.FindStringSubmatch(spec)
	if m == nil {
		return "", "", false
	}
	target = m[2]
	if m[1] != "" {
		target = m[1] + "@" + m[2]
	}
	return target, m[3], true
}

func isRemoteSpec(spec string) bool { _, _, ok := parseRemote(spec); return ok }

// ParseSide interpreta una ruta como local o remota.
func ParseSide(spec string) Side {
	if t, p, ok := parseRemote(spec); ok {
		return &remoteSide{target: t, path: p}
	}
	return &localSide{root: spec}
}

// baseName devuelve el nombre final de una ruta (local o remota).
func baseName(spec string) string {
	if _, p, ok := parseRemote(spec); ok {
		spec = p
	}
	return path.Base(filepath.ToSlash(spec))
}

// ---------- local ----------

type localSide struct{ root string }

func (l *localSide) Remote() bool { return false }

func (l *localSide) abs(rel string) string {
	if rel == "" {
		return l.root
	}
	return filepath.Join(l.root, filepath.FromSlash(rel))
}

func (l *localSide) Stat() (bool, int64, error) {
	st, err := os.Stat(l.root)
	if err != nil {
		return false, 0, err
	}
	return st.IsDir(), st.Size(), nil
}

func (l *localSide) List(excludes []string, warns *[]string) (map[string]entry, error) {
	root := filepath.Clean(l.root)
	out := map[string]entry{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			*warns = append(*warns, err.Error())
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			return nil
		}
		if excluded(rel, excludes) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			*warns = append(*warns, err.Error())
			return nil
		}
		e := entry{size: info.Size()}
		if info.Mode()&fs.ModeSymlink != 0 {
			e.symlink = true
			if t, err := os.Readlink(p); err == nil {
				e.link = t
			}
		}
		out[filepath.ToSlash(rel)] = e
		return nil
	})
	return out, nil
}

func (l *localSide) Hash(rels []string) (map[string]string, error) {
	out := make(map[string]string, len(rels))
	for _, rel := range rels {
		f, err := os.Open(l.abs(rel))
		if err != nil {
			continue // queda sin hash: el llamador lo marca como error
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err == nil {
			out[rel] = hex.EncodeToString(h.Sum(nil))
		}
	}
	return out, nil
}

func (l *localSide) Read(rel string, limit int64) ([]byte, error) {
	p := l.abs(rel)
	st, err := os.Stat(p)
	if os.IsNotExist(err) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s es un directorio", p)
	}
	if st.Size() > limit {
		return nil, errTooBig
	}
	return os.ReadFile(p)
}

// ---------- remoto por SSH ----------

// sshMux comparte una conexión SSH por servidor (ControlMaster) para no
// renegociar en cada comando. Se limpia al salir.
var sshMux = struct {
	sync.Mutex
	dir     string
	targets map[string]bool
}{targets: map[string]bool{}}

func sshBaseArgs(target string) []string {
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "LogLevel=ERROR", "-o", "ServerAliveInterval=15"}
	if runtime.GOOS != "windows" {
		sshMux.Lock()
		if sshMux.dir == "" {
			if d, err := os.MkdirTemp("", "dd"); err == nil {
				sshMux.dir = d
			}
		}
		dir := sshMux.dir
		sshMux.targets[target] = true
		sshMux.Unlock()
		if dir != "" {
			args = append(args, "-o", "ControlMaster=auto", "-o", "ControlPath="+filepath.Join(dir, "%C"), "-o", "ControlPersist=120")
		}
	}
	return args
}

// cleanupSSH cierra las conexiones compartidas y borra el directorio de sockets.
func cleanupSSH() {
	sshMux.Lock()
	defer sshMux.Unlock()
	if sshMux.dir == "" {
		return
	}
	for t := range sshMux.targets {
		exec.Command("ssh", "-O", "exit", "-o", "ControlPath="+filepath.Join(sshMux.dir, "%C"), t).Run()
	}
	os.RemoveAll(sshMux.dir)
	sshMux.dir = ""
}

type remoteSide struct {
	target string // [usuario@]host
	path   string
}

func (r *remoteSide) Remote() bool { return true }

func (r *remoteSide) spec(p string) string { return r.target + ":" + p }

// shq entrecomilla un valor para el shell remoto (POSIX).
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// cdRoot es el prefijo que entra al directorio raíz remoto ("~" y vacío = home).
func (r *remoteSide) cdRoot() string {
	switch {
	case r.path == "" || r.path == "~":
		return `cd -- "$HOME"`
	case strings.HasPrefix(r.path, "~/"):
		return `cd -- "$HOME"/` + shq(r.path[2:])
	}
	return "cd -- " + shq(r.path)
}

// noise filtra de stderr los avisos de ssh que no son el error real.
func cleanStderr(s string) string {
	var keep []string
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "**") || strings.Contains(ln, "post-quantum") {
			continue
		}
		keep = append(keep, ln)
	}
	if len(keep) > 4 {
		keep = keep[len(keep)-4:]
	}
	return strings.Join(keep, " · ")
}

// run ejecuta un script en el servidor, con sudo si se pidió -sudo.
func (r *remoteSide) run(script string, stdin io.Reader, timeout time.Duration) ([]byte, string, int, error) {
	if useSudo {
		st, err := r.sudoFor()
		if err != nil {
			return nil, "", 0, err
		}
		script, stdin = wrapSudo(script, stdin, st)
	}
	return r.runRaw(script, stdin, timeout)
}

// runRaw ejecuta un script en el servidor. code es el código de salida remoto (255 = fallo de ssh).
func (r *remoteSide) runRaw(script string, stdin io.Reader, timeout time.Duration) (out []byte, errOut string, code int, err error) {
	if _, e := exec.LookPath("ssh"); e != nil {
		return nil, "", 0, fmt.Errorf("no encuentro el comando ssh en esta máquina")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	args := append(sshBaseArgs(r.target), "--", r.target, script)
	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.Stdin = stdin
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return nil, "", 0, fmt.Errorf("tiempo agotado hablando con %s", r.target)
	}
	if ee, ok := runErr.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if runErr != nil {
		return nil, "", 0, runErr
	}
	return so.Bytes(), cleanStderr(se.String()), code, nil
}

func (r *remoteSide) sshErr(msg string, code int) error {
	if code == 255 {
		hint := ""
		if strings.Contains(msg, "Permission denied") {
			hint = " (la herramienta no puede pedir contraseña: usa llave SSH o ssh-agent)"
		} else if strings.Contains(msg, "Host key verification failed") {
			hint = " (conéctate una vez con `ssh " + r.target + "` en una terminal para aceptar la huella)"
		}
		return fmt.Errorf("ssh a %s falló: %s%s", r.target, msg, hint)
	}
	return fmt.Errorf("%s: %s", r.target, msg)
}

func (r *remoteSide) Stat() (bool, int64, error) {
	script := fmt.Sprintf(`p=%s; case "$p" in ""|"~") p="$HOME";; "~/"*) p="$HOME/${p#\~/}";; esac; `+
		`if [ -d "$p" ]; then echo d 0; elif [ -f "$p" ]; then echo f $(stat -c %%s -- "$p"); else echo "no existe o sin acceso: $p" >&2; exit 3; fi`, shq(r.path))
	out, msg, code, err := r.run(script, nil, 30*time.Second)
	if err != nil {
		return false, 0, err
	}
	if code != 0 {
		return false, 0, r.sshErr(msg, code)
	}
	f := strings.Fields(string(out))
	if len(f) != 2 {
		return false, 0, fmt.Errorf("respuesta inesperada de %s", r.target)
	}
	size, _ := strconv.ParseInt(f[1], 10, 64)
	return f[0] == "d", size, nil
}

func (r *remoteSide) List(excludes []string, warns *[]string) (map[string]entry, error) {
	prune := ""
	if len(excludes) > 0 {
		var conds []string
		for _, x := range excludes {
			conds = append(conds, "-name "+shq(x), "-path "+shq("./"+x))
		}
		prune = `\( ` + strings.Join(conds, " -o ") + ` \) -prune -o `
	}
	script := r.cdRoot() + ` || { echo "no existe o sin acceso: ` + strings.ReplaceAll(r.path, `"`, "") + `" >&2; exit 3; }; ` +
		`find . ` + prune + `\( -type f -o -type l \) -printf '%y\t%s\t%P\t%l\0'`
	out, msg, code, err := r.run(script, nil, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	if code != 0 && len(out) == 0 {
		return nil, r.sshErr(msg, code)
	}
	if code != 0 && msg != "" {
		*warns = append(*warns, r.target+": "+msg)
	}
	res := map[string]entry{}
	for _, rec := range bytes.Split(out, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		f := strings.SplitN(string(rec), "\t", 4)
		if len(f) < 4 || f[2] == "" {
			continue
		}
		rel := f[2]
		if excluded(rel, excludes) {
			continue
		}
		size, _ := strconv.ParseInt(f[1], 10, 64)
		res[rel] = entry{size: size, symlink: f[0] == "l", link: f[3]}
	}
	return res, nil
}

// unescapeSum deshace el escapado de nombres que hace sha256sum (\\ y \n).
func unescapeSum(s string) string {
	s = strings.ReplaceAll(s, `\\`, "\x00")
	s = strings.ReplaceAll(s, `\n`, "\n")
	return strings.ReplaceAll(s, "\x00", `\`)
}

func (r *remoteSide) Hash(rels []string) (map[string]string, error) {
	res := map[string]string{}
	if len(rels) == 0 {
		return res, nil
	}
	var script string
	var stdin io.Reader
	if len(rels) == 1 && rels[0] == "" { // el propio archivo raíz
		script = `p=` + shq(r.path) + `; case "$p" in "~/"*) p="$HOME/${p#\~/}";; esac; sha256sum -- "$p"`
	} else {
		script = r.cdRoot() + ` && xargs -0 sha256sum --`
		var sb strings.Builder
		for _, rel := range rels {
			sb.WriteString(rel)
			sb.WriteByte(0)
		}
		stdin = strings.NewReader(sb.String())
	}
	out, msg, code, err := r.run(script, stdin, 10*time.Minute)
	if err != nil {
		return nil, err
	}
	if code == 255 || (code != 0 && len(out) == 0) {
		return nil, r.sshErr(msg, code)
	}
	for _, ln := range strings.Split(string(out), "\n") {
		esc := strings.HasPrefix(ln, `\`)
		ln = strings.TrimPrefix(ln, `\`)
		if len(ln) < 67 || ln[64] != ' ' {
			continue
		}
		name := ln[66:]
		if esc {
			name = unescapeSum(name)
		}
		if len(rels) == 1 && rels[0] == "" {
			name = ""
		}
		res[name] = ln[:64]
	}
	return res, nil
}

func (r *remoteSide) Read(rel string, limit int64) ([]byte, error) {
	var file string
	if rel == "" {
		file = `p=` + shq(r.path) + `; case "$p" in "~/"*) p="$HOME/${p#\~/}";; esac`
	} else {
		file = `p=` + shq(r.path) + `; case "$p" in ""|"~") p="$HOME";; "~/"*) p="$HOME/${p#\~/}";; esac; p="$p"/` + shq(rel)
	}
	script := file + fmt.Sprintf(`; if [ -f "$p" ]; then s=$(stat -c %%s -- "$p"); if [ "$s" -gt %d ]; then exit 45; fi; cat -- "$p"; else exit 44; fi`, limit)
	out, msg, code, err := r.run(script, nil, 2*time.Minute)
	if err != nil {
		return nil, err
	}
	switch code {
	case 0:
		return out, nil
	case 44:
		return nil, os.ErrNotExist
	case 45:
		return nil, errTooBig
	}
	return nil, r.sshErr(msg, code)
}

// Browse lista un directorio remoto para el selector de rutas de la interfaz.
func (r *remoteSide) Browse() (*lsResp, error) {
	script := r.cdRoot() + ` 2>/dev/null || { echo "no existe o sin acceso" >&2; exit 3; }; pwd -P; find . -mindepth 1 -maxdepth 1 -printf '%Y\t%f\0'`
	out, msg, code, err := r.run(script, nil, 30*time.Second)
	if err != nil {
		return nil, err
	}
	if code != 0 && len(out) == 0 {
		return nil, r.sshErr(msg, code)
	}
	nl := bytes.IndexByte(out, '\n')
	if nl < 0 {
		return nil, fmt.Errorf("respuesta inesperada de %s", r.target)
	}
	abs := string(out[:nl])
	resp := &lsResp{Path: r.spec(abs), Entries: []lsEntry{}}
	if abs != "/" {
		resp.Parent = r.spec(path.Dir(abs))
	}
	for _, rec := range bytes.Split(out[nl+1:], []byte{0}) {
		f := strings.SplitN(string(rec), "\t", 2)
		if len(f) == 2 && f[1] != "" {
			resp.Entries = append(resp.Entries, lsEntry{Name: f[1], IsDir: f[0] == "d"})
		}
	}
	sort.Slice(resp.Entries, func(i, j int) bool {
		a, b := resp.Entries[i], resp.Entries[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return resp, nil
}

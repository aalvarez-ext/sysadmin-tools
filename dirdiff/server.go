package main

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
)

//go:embed web/index.html
var indexHTML []byte

const maxDiffBytes = 8 << 20 // 8 MB por archivo

type server struct {
	token    string
	excludes []string
	public   bool // escucha fuera de loopback
	hostname string
	edit     bool // permite escribir archivos (flag -edit)
	mu       sync.Mutex
	roots    map[string]bool // rutas comparadas: único lugar donde se puede escribir
}

// primaryIP devuelve la IPv4 con la que esta máquina sale a la red; si no hay
// ruta, la primera IPv4 no-loopback de una interfaz activa.
func primaryIP() string {
	if c, err := net.Dial("udp", "192.0.2.1:9"); err == nil { // no envía paquetes
		defer c.Close()
		if ua, ok := c.LocalAddr().(*net.UDPAddr); ok && !ua.IP.IsLoopback() {
			return ua.IP.String()
		}
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLoopback() && !ipn.IP.IsLinkLocalUnicast() {
			return ipn.IP.String()
		}
	}
	return ""
}

func serve(listen string, port int, open, edit bool, a, b string, excludes []string) error {
	tok := make([]byte, 16)
	if _, err := rand.Read(tok); err != nil {
		return err
	}
	s := &server{token: hex.EncodeToString(tok), excludes: excludes, edit: edit, roots: map[string]bool{}}
	s.hostname, _ = os.Hostname()
	s.hostname = strings.ToLower(s.hostname)
	if ip := net.ParseIP(listen); ip == nil || !ip.IsLoopback() {
		s.public = true
	}

	ln, err := net.Listen("tcp", net.JoinHostPort(listen, fmt.Sprint(port)))
	if err != nil {
		return err
	}
	realPort := ln.Addr().(*net.TCPAddr).Port
	// Host que se muestra y se abre en el navegador.
	shown := "127.0.0.1"
	if s.public {
		if ip := primaryIP(); ip != "" {
			shown = ip
		}
	}
	if listen != "0.0.0.0" && listen != "::" && listen != "" {
		shown = listen
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.index)
	mux.HandleFunc("/api/compare", s.guard(s.apiCompare))
	mux.HandleFunc("/api/diff", s.guard(s.apiDiff))
	mux.HandleFunc("/api/ls", s.guard(s.apiLs))
	mux.HandleFunc("/api/config", s.guard(s.apiConfig))
	mux.HandleFunc("/api/file", s.guard(s.apiFile))
	mux.HandleFunc("/api/save", s.editGuard(s.apiSave))
	mux.HandleFunc("/api/apply", s.editGuard(s.apiApply))
	mux.HandleFunc("/api/copy", s.editGuard(s.apiCopy))
	mux.HandleFunc("/api/restore", s.editGuard(s.apiRestore))

	url := fmt.Sprintf("http://%s:%d/?t=%s", shown, realPort, s.token)
	if a != "" && b != "" {
		url += "&a=" + queryEscape(a) + "&b=" + queryEscape(b)
		for _, x := range excludes {
			url += "&x=" + queryEscape(x)
		}
	}
	fmt.Println("dirdiff escuchando en", url)
	if s.public {
		fmt.Printf("⚠  Accesible desde la red (%s). Quien tenga esa URL puede leer los archivos que tu usuario puede leer; usa -local para restringirlo a esta máquina.\n", ln.Addr())
	}
	if edit {
		msg := "✎  Edición HABILITADA: la interfaz puede modificar archivos (respaldos en ~/.dirdiff/backups, con deshacer)."
		if s.public {
			msg += "\n⚠  Y está accesible desde la red: considera usar -local."
		}
		fmt.Println(msg)
	}
	fmt.Println("Ctrl+C para salir.")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; cleanupSSH(); os.Exit(0) }()
	if open {
		openBrowser(url)
	}
	return http.Serve(ln, mux)
}

func queryEscape(s string) string {
	var sb strings.Builder
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '/':
			sb.WriteByte(c)
		default:
			fmt.Fprintf(&sb, "%%%02X", c)
		}
	}
	return sb.String()
}

// guard exige el token y un Host local (defensa contra DNS rebinding y
// páginas web externas que intenten leer tus archivos).
func (s *server) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if !s.hostAllowed(host) {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		if r.Header.Get("X-Token") != s.token {
			http.Error(w, "token inválido", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(indexHTML)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	http.Error(w, err.Error(), code)
}

func (s *server) apiCompare(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ex := q["x"]
	res, err := Compare(q.Get("a"), q.Get("b"), ex)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	s.addRoots(q.Get("a"), q.Get("b"))
	writeJSON(w, res)
}

// Row es una fila del diff lado a lado.
type Row struct {
	K  string `json:"k"` // eq | del | add | chg
	L  string `json:"l"`
	R  string `json:"r"`
	LN int    `json:"ln,omitempty"`
	RN int    `json:"rn,omitempty"`
}

type diffResp struct {
	Binary   bool   `json:"binary"`
	TooBig   bool   `json:"tooBig"`
	Rows     []Row  `json:"rows"`
	Changed  int    `json:"changed"` // filas que no son iguales
	EOLOnly  bool   `json:"eolOnly"` // difieren solo en saltos de línea
	ShaA     string `json:"shaA"`
	ShaB     string `json:"shaB"`
	MissingA bool   `json:"missingA"`
	MissingB bool   `json:"missingB"`
	Error    string `json:"error,omitempty"`
}

func (s *server) apiDiff(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rel := ""
	if p := q.Get("path"); p != "" && !q.Has("file") {
		clean := path.Clean(filepath.ToSlash(p))
		if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
			fail(w, http.StatusBadRequest, fmt.Errorf("ruta inválida"))
			return
		}
		rel = clean
	}
	var resp diffResp
	var da, db []byte
	var errA, errB error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); da, errA = ParseSide(q.Get("a")).Read(rel, maxDiffBytes) }()
	go func() { defer wg.Done(); db, errB = ParseSide(q.Get("b")).Read(rel, maxDiffBytes) }()
	wg.Wait()
	resp.MissingA, resp.MissingB = os.IsNotExist(errA), os.IsNotExist(errB)
	for _, e := range []error{errA, errB} {
		if e == errTooBig {
			resp.TooBig = true
			writeJSON(w, resp)
			return
		}
		if e != nil && !os.IsNotExist(e) {
			fail(w, http.StatusInternalServerError, e)
			return
		}
	}
	resp.ShaA, resp.ShaB = "none", "none"
	if !resp.MissingA {
		resp.ShaA = shaHex(da)
	}
	if !resp.MissingB {
		resp.ShaB = shaHex(db)
	}
	if bytes.IndexByte(da, 0) >= 0 || bytes.IndexByte(db, 0) >= 0 {
		resp.Binary = true
		writeJSON(w, resp)
		return
	}
	a, b := splitLines(string(da)), splitLines(string(db))
	ops, ok := computeOps(a, b)
	if !ok {
		resp.TooBig = true
		writeJSON(w, resp)
		return
	}
	resp.Rows = opsToRows(ops)
	for _, r := range resp.Rows {
		if r.K != "eq" {
			resp.Changed++
		}
	}
	if resp.Changed == 0 && !bytes.Equal(da, db) {
		resp.EOLOnly = true
	}
	writeJSON(w, resp)
}

var errTooBig = fmt.Errorf("archivo demasiado grande")

func readLimited(p string) ([]byte, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s es un directorio", p)
	}
	if st.Size() > maxDiffBytes {
		return nil, errTooBig
	}
	return os.ReadFile(p)
}

// opsToRows agrupa las ediciones en filas lado a lado: dentro de cada bloque
// de cambios, empareja eliminaciones con adiciones ("chg").
func opsToRows(ops []op) []Row {
	var rows []Row
	var dels, adds []op
	flush := func() {
		n := max(len(dels), len(adds))
		for i := 0; i < n; i++ {
			var r Row
			switch {
			case i < len(dels) && i < len(adds):
				r = Row{K: "chg", L: dels[i].line, R: adds[i].line, LN: dels[i].aIdx + 1, RN: adds[i].bIdx + 1}
			case i < len(dels):
				r = Row{K: "del", L: dels[i].line, LN: dels[i].aIdx + 1}
			default:
				r = Row{K: "add", R: adds[i].line, RN: adds[i].bIdx + 1}
			}
			rows = append(rows, r)
		}
		dels, adds = dels[:0], adds[:0]
	}
	for _, o := range ops {
		switch o.kind {
		case '-':
			dels = append(dels, o)
		case '+':
			adds = append(adds, o)
		default:
			flush()
			rows = append(rows, Row{K: "eq", L: o.line, R: o.line, LN: o.aIdx + 1, RN: o.bIdx + 1})
		}
	}
	flush()
	return rows
}

type lsEntry struct {
	Name  string `json:"name"`
	IsDir bool   `json:"isDir"`
}

type lsResp struct {
	Path    string    `json:"path"`
	Parent  string    `json:"parent"`
	Entries []lsEntry `json:"entries"`
	Roots   []string  `json:"roots,omitempty"`
}

// apiLs lista un directorio para el selector de rutas de la interfaz.
func (s *server) apiLs(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if t, rp, ok := parseRemote(p); ok {
		resp, err := (&remoteSide{target: t, path: rp}).Browse()
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, resp)
		return
	}
	if p == "" {
		p, _ = os.UserHomeDir()
	}
	p = filepath.Clean(p)
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		p = filepath.Dir(p)
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	resp := lsResp{Path: p, Parent: filepath.Dir(p), Entries: []lsEntry{}}
	if resp.Parent == p {
		resp.Parent = ""
	}
	for _, e := range ents {
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(p, e.Name())); err == nil {
				isDir = st.IsDir()
			}
		}
		resp.Entries = append(resp.Entries, lsEntry{e.Name(), isDir})
	}
	sort.Slice(resp.Entries, func(i, j int) bool {
		a, b := resp.Entries[i], resp.Entries[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	if runtime.GOOS == "windows" {
		for c := 'A'; c <= 'Z'; c++ {
			if _, err := os.Stat(string(c) + ":\\"); err == nil {
				resp.Roots = append(resp.Roots, string(c)+":\\")
			}
		}
	}
	writeJSON(w, resp)
}

func openBrowser(url string) {
	var cmds [][]string
	switch {
	case os.Getenv("WSL_DISTRO_NAME") != "":
		cmds = [][]string{{"wslview", url}, {"cmd.exe", "/c", "start", "", strings.ReplaceAll(url, "&", "^&")}, {"xdg-open", url}}
	case runtime.GOOS == "darwin":
		cmds = [][]string{{"open", url}}
	case runtime.GOOS == "windows":
		cmds = [][]string{{"rundll32", "url.dll,FileProtocolHandler", url}}
	default:
		cmds = [][]string{{"xdg-open", url}}
	}
	for _, c := range cmds {
		if exec.Command(c[0], c[1:]...).Start() == nil {
			return
		}
	}
	fmt.Println("No pude abrir el navegador; abre la URL manualmente.")
}

// hostAllowed valida la cabecera Host. En modo local solo loopback; en modo
// red, IPs literales (no sufren DNS rebinding), localhost y el nombre del equipo.
func (s *server) hostAllowed(host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	if !s.public {
		return ip != nil && ip.IsLoopback()
	}
	if ip != nil {
		return true
	}
	return s.hostname != "" && (host == s.hostname || strings.HasPrefix(host, s.hostname+"."))
}

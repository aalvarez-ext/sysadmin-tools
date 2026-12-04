package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html
var indexHTML []byte

// Preset de wsinfocomsybase (testing). Todo es editable desde la página.
var presetInfocom = Solicitud{
	Etiqueta: "wsinfocomsybase",
	Destinos: []Destino{
		{Nombre: "ptest1", URL: "http://192.168.221.61:10011/rest/consulta", SSH: "ptest1-user", Contenedor: "ws-infocom-sybase", Log: "/u01/logs/ws-infocom-sybase.log"},
		{Nombre: "ptest2", URL: "http://192.168.221.62:10011/rest/consulta", SSH: "ptest2-user", Contenedor: "ws-infocom-sybase", Log: "/u01/logs/ws-infocom-sybase.log"},
	},
	Metodo:    "POST",
	Cuerpo:    `{"rutAfectado":"{{rut}}"}`,
	Headers:   []string{"Content-Type: application/json", "codUsuario: {{usuario}}", "pasUsuario: {{clave}}"},
	Ruts:      []string{"11111111-1"},
	CodigosOK: "0,1",
	N:         50, C: 1, W: 2, TimeoutS: 30, Umbral: 1000,
	PausaMs: 0,
}

// Solicitud es lo que envía la página para iniciar una medición.
type Solicitud struct {
	Etiqueta    string    `json:"etiqueta"`
	Destinos    []Destino `json:"destinos"`
	Metodo      string    `json:"metodo"`
	Cuerpo      string    `json:"cuerpo"`
	Headers     []string  `json:"headers"`
	Ruts        []string  `json:"ruts"`
	Usuario     string    `json:"usuario"`
	Clave       string    `json:"clave,omitempty"` // nunca se guarda ni se devuelve
	CodigosOK   string    `json:"codigos_ok"`
	Espera      string    `json:"espera"`
	Prohibido   string    `json:"prohibido"`
	N           int       `json:"n"`
	C           int       `json:"c"`
	W           int       `json:"w"`
	PausaMs     int       `json:"pausa_ms"`
	DuracionMin float64   `json:"duracion_min"`
	TimeoutS    float64   `json:"timeout_s"`
	Nueva       bool      `json:"nueva"`
	Inseguro    bool      `json:"inseguro"`
	Umbral      float64   `json:"umbral"`
}

type Trabajo struct {
	ID        string     `json:"id"`
	Inicio    time.Time  `json:"inicio"`
	Fin       *time.Time `json:"fin,omitempty"`
	Params    Solicitud  `json:"params"`
	Medidas   []Medida   `json:"medidas"`
	Resumen   []Resumen  `json:"resumen,omitempty"`
	Terminado bool       `json:"terminado"`
	Muestra   string     `json:"-"` // primera respuesta: solo en memoria (puede traer datos personales)

	mu     sync.Mutex
	cancel context.CancelFunc
}

type servidor struct {
	token    string
	public   bool
	hostname string
	dirHist  string
	mu       sync.Mutex
	trabajos map[string]*Trabajo
}

func mainWeb(args []string) {
	fs := flag.NewFlagSet("web", flag.ExitOnError)
	puerto := fs.Int("p", 8091, "puerto (0 = cualquiera libre)")
	listen := fs.String("listen", "127.0.0.1", "dirección donde escuchar (0.0.0.0 para la red)")
	noOpen := fs.Bool("no-open", false, "no abrir el navegador")
	fs.Parse(args)

	tok := make([]byte, 16)
	rand.Read(tok)
	s := &servidor{token: hex.EncodeToString(tok), trabajos: map[string]*Trabajo{}, dirHist: dirHistorial()}
	s.hostname, _ = os.Hostname()
	s.hostname = strings.ToLower(s.hostname)
	if ip := net.ParseIP(*listen); ip == nil || !ip.IsLoopback() {
		s.public = true
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(*listen, fmt.Sprint(*puerto)))
	if err != nil && *puerto != 0 {
		ln, err = net.Listen("tcp", net.JoinHostPort(*listen, "0")) // puerto ocupado: uno libre
	}
	if err != nil {
		fatal("%v", err)
	}
	shown := *listen
	if s.public {
		if ip := primaryIP(); ip != "" {
			shown = ip
		}
	}
	url := fmt.Sprintf("http://%s:%d/?t=%s", shown, ln.Addr().(*net.TCPAddr).Port, s.token)

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.index)
	mux.HandleFunc("/api/preset", s.guard(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, presetInfocom) }))
	mux.HandleFunc("/api/run", s.guard(s.apiRun))
	mux.HandleFunc("/api/job", s.guard(s.apiJob))
	mux.HandleFunc("/api/stop", s.guard(s.apiStop))
	mux.HandleFunc("/api/csv", s.guard(s.apiCSV))
	mux.HandleFunc("/api/historial", s.guard(s.apiHistorial))
	mux.HandleFunc("/api/historial/borrar", s.guard(s.apiBorrar))
	mux.HandleFunc("/api/logs", s.guard(s.apiLogs))

	fmt.Printf("\n  %s%s◆ wsbench%s %s· medición de tiempos de respuesta%s\n\n", cB, cVer, cR, cDim, cR)
	fmt.Printf("  %sURL%s        %s%s%s\n", cDim, cR, cCia, url, cR)
	fmt.Printf("  %sescucha%s    %s", cDim, cR, ln.Addr())
	if s.public {
		fmt.Printf("  %s(accesible desde la red, protegido por token)%s", cNar, cR)
	}
	fmt.Printf("\n  %shistorial%s  %s\n\n  %sCtrl+C para salir%s\n\n", cDim, cR, s.dirHist, cDim, cR)
	if !*noOpen {
		abrirNavegador(url)
	}
	if err := http.Serve(ln, mux); err != nil {
		fatal("%v", err)
	}
}

func dirHistorial() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		h, _ := os.UserHomeDir()
		base = filepath.Join(h, ".local", "share")
	}
	return filepath.Join(base, "wsbench", "historial")
}

func (s *servidor) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if !s.hostOK(r) {
		http.Error(w, "host no permitido", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; img-src 'self' data:")
	w.Write(indexHTML)
}

// guard exige el token (cabecera X-Token o ?t= para descargas) y un Host válido.
func (s *servidor) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.hostOK(r) {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		t := r.Header.Get("X-Token")
		if t == "" && r.Method == http.MethodGet {
			t = r.URL.Query().Get("t")
		}
		if t != s.token {
			http.Error(w, "token inválido", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func (s *servidor) hostOK(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	if !s.public {
		return ip != nil && ip.IsLoopback()
	}
	return ip != nil || (s.hostname != "" && (host == s.hostname || strings.HasPrefix(host, s.hostname+".")))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func httpErr(w http.ResponseWriter, code int, f string, a ...any) {
	http.Error(w, fmt.Sprintf(f, a...), code)
}

func (s *servidor) apiRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpErr(w, 405, "POST")
		return
	}
	var q Solicitud
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		httpErr(w, 400, "JSON inválido: %v", err)
		return
	}
	if err := validar(&q); err != nil {
		httpErr(w, 400, "%v", err)
		return
	}
	var hs []string
	for _, h := range q.Headers {
		h = strings.ReplaceAll(h, "{{usuario}}", q.Usuario)
		h = strings.ReplaceAll(h, "{{clave}}", q.Clave)
		if strings.TrimSpace(h) != "" {
			hs = append(hs, h)
		}
	}
	hs = completarHeaders(hs, q.Cuerpo, "")
	timeout := time.Duration(q.TimeoutS * float64(time.Second))
	cfg := &Config{
		Metodo: q.Metodo, Cuerpo: q.Cuerpo, Ruts: q.Ruts, Headers: hs, Espera: q.Espera, Prohibido: q.Prohibido,
		CodigosOK: parseCodigos(q.CodigosOK), Timeout: timeout, GuardarR: true,
		Cliente: nuevoCliente(q.C, q.Nueva, q.Inseguro, timeout),
	}
	plan := Plan{Destinos: q.Destinos, N: q.N, C: q.C, W: q.W,
		Pausa: time.Duration(q.PausaMs) * time.Millisecond, Duracion: time.Duration(q.DuracionMin * float64(time.Minute))}
	q.Clave = "" // desde aquí no se conserva

	id := time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(randBytes(2))
	ctx, cancel := context.WithCancel(context.Background())
	t := &Trabajo{ID: id, Inicio: time.Now(), Params: q, cancel: cancel}
	s.mu.Lock()
	s.trabajos[id] = t
	s.mu.Unlock()

	go func() {
		Ejecutar(ctx, cfg, plan, func(m Medida) {
			t.mu.Lock()
			if t.Muestra == "" && m.Cuerpo != "" {
				t.Muestra = m.Cuerpo
				if len(t.Muestra) > 8192 {
					t.Muestra = t.Muestra[:8192] + "…"
				}
			}
			m.Cuerpo = ""
			t.Medidas = append(t.Medidas, m)
			t.mu.Unlock()
		})
		t.mu.Lock()
		fin := time.Now()
		t.Fin, t.Terminado = &fin, true
		t.Resumen = resumenTrabajo(t)
		t.mu.Unlock()
		if err := s.guardar(t); err != nil {
			fmt.Fprintf(os.Stderr, "historial: %v\n", err)
		}
		// liberar memoria de trabajos viejos (quedan en el historial en disco)
		s.mu.Lock()
		for k, v := range s.trabajos {
			if v.Terminado && v.Fin != nil && time.Since(*v.Fin) > time.Hour {
				delete(s.trabajos, k)
			}
		}
		s.mu.Unlock()
	}()
	writeJSON(w, map[string]string{"id": id})
}

func randBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

var reNombreSeguro = regexp.MustCompile(`^[A-Za-z0-9._@/:-]+$`)

func validar(q *Solicitud) error {
	if len(q.Destinos) == 0 {
		return errors.New("no hay destinos")
	}
	if len(q.Destinos) > 10 {
		return errors.New("máximo 10 destinos")
	}
	for i, d := range q.Destinos {
		if !strings.HasPrefix(d.URL, "http://") && !strings.HasPrefix(d.URL, "https://") {
			return fmt.Errorf("destino %d: la URL debe empezar con http:// o https://", i+1)
		}
		if q.Destinos[i].Nombre == "" {
			q.Destinos[i].Nombre = nombreCorto(d.URL)
		}
	}
	if q.Metodo == "" {
		q.Metodo = "GET"
		if q.Cuerpo != "" {
			q.Metodo = "POST"
		}
	}
	q.Metodo = strings.ToUpper(q.Metodo)
	var ruts []string
	for _, r := range q.Ruts {
		if r = strings.TrimSpace(r); r != "" {
			ruts = append(ruts, r)
		}
	}
	q.Ruts = ruts
	if strings.Contains(q.Cuerpo, "{{rut}}") && len(q.Ruts) == 0 {
		return errors.New("el cuerpo usa {{rut}} pero no hay RUTs")
	}
	q.C = min(max(q.C, 1), 50)
	q.W = min(max(q.W, 0), 50)
	if q.N < 0 {
		q.N = 0
	}
	if q.N == 0 && q.DuracionMin <= 0 && q.PausaMs < 100 {
		return errors.New("monitoreo sin límite: indica una pausa de al menos 100 ms o una duración")
	}
	if q.TimeoutS <= 0 {
		q.TimeoutS = 30
	}
	if q.Umbral <= 0 {
		q.Umbral = 1000
	}
	return nil
}

func resumenTrabajo(t *Trabajo) []Resumen {
	por := make([][]Medida, len(t.Params.Destinos))
	for _, m := range t.Medidas {
		if m.Destino < len(por) {
			por[m.Destino] = append(por[m.Destino], m)
		}
	}
	rs := make([]Resumen, len(por))
	for i, ms := range por {
		rs[i] = resumir(t.Params.Destinos[i].Nombre, ms, t.Params.Umbral)
	}
	return rs
}

func (s *servidor) buscar(id string) (*Trabajo, error) {
	s.mu.Lock()
	t := s.trabajos[id]
	s.mu.Unlock()
	if t != nil {
		return t, nil
	}
	return s.cargar(id)
}

func (s *servidor) apiJob(w http.ResponseWriter, r *http.Request) {
	t, err := s.buscar(r.URL.Query().Get("id"))
	if err != nil {
		httpErr(w, 404, "no existe: %v", err)
		return
	}
	desde := 0
	fmt.Sscan(r.URL.Query().Get("desde"), &desde)
	t.mu.Lock()
	defer t.mu.Unlock()
	desde = min(max(desde, 0), len(t.Medidas))
	out := struct {
		ID        string     `json:"id"`
		Inicio    time.Time  `json:"inicio"`
		Fin       *time.Time `json:"fin,omitempty"`
		Params    Solicitud  `json:"params"`
		Medidas   []Medida   `json:"medidas"`
		Total     int        `json:"total"`
		Terminado bool       `json:"terminado"`
		Muestra   string     `json:"muestra,omitempty"`
		Resumen   []Resumen  `json:"resumen,omitempty"`
	}{t.ID, t.Inicio, t.Fin, t.Params, t.Medidas[desde:], len(t.Medidas), t.Terminado, "", t.Resumen}
	if r.URL.Query().Get("muestra") == "1" {
		out.Muestra = t.Muestra
	}
	writeJSON(w, out)
}

func (s *servidor) apiStop(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	t := s.trabajos[r.URL.Query().Get("id")]
	s.mu.Unlock()
	if t == nil {
		httpErr(w, 404, "no existe")
		return
	}
	t.cancel()
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *servidor) apiCSV(w http.ResponseWriter, r *http.Request) {
	t, err := s.buscar(r.URL.Query().Get("id"))
	if err != nil {
		httpErr(w, 404, "no existe")
		return
	}
	t.mu.Lock()
	por := make([][]Medida, len(t.Params.Destinos))
	for _, m := range t.Medidas {
		por[m.Destino] = append(por[m.Destino], m)
	}
	ds := t.Params.Destinos
	t.mu.Unlock()
	for _, ms := range por {
		sort.Slice(ms, func(a, b int) bool { return ms[a].N < ms[b].N })
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="wsbench-%s.csv"`, t.ID))
	tmp, err := os.CreateTemp("", "wsbench-*.csv")
	if err != nil {
		httpErr(w, 500, "%v", err)
		return
	}
	defer os.Remove(tmp.Name())
	escribirCSV(tmp, ds, por)
	tmp.Seek(0, 0)
	http.ServeContent(w, r, "", time.Time{}, tmp)
	tmp.Close()
}

// ---- historial en disco ----

var reID = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9a-f]{4}$`)

func (s *servidor) guardar(t *Trabajo) error {
	if err := os.MkdirAll(s.dirHist, 0o700); err != nil {
		return err
	}
	t.mu.Lock()
	b, err := json.Marshal(t)
	t.mu.Unlock()
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dirHist, t.ID+".json"), b, 0o600)
}

func (s *servidor) cargar(id string) (*Trabajo, error) {
	if !reID.MatchString(id) {
		return nil, errors.New("id inválido")
	}
	b, err := os.ReadFile(filepath.Join(s.dirHist, id+".json"))
	if err != nil {
		return nil, err
	}
	var t Trabajo
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	t.cancel = func() {}
	return &t, nil
}

type itemHist struct {
	ID       string    `json:"id"`
	Inicio   time.Time `json:"inicio"`
	Fin      time.Time `json:"fin"`
	Etiqueta string    `json:"etiqueta"`
	Ruts     int       `json:"ruts"`
	Resumen  []Resumen `json:"resumen"`
}

func (s *servidor) apiHistorial(w http.ResponseWriter, r *http.Request) {
	ents, _ := os.ReadDir(s.dirHist)
	var out []itemHist
	for _, e := range ents {
		id := strings.TrimSuffix(e.Name(), ".json")
		if !reID.MatchString(id) {
			continue
		}
		t, err := s.cargar(id)
		if err != nil {
			continue
		}
		it := itemHist{ID: t.ID, Inicio: t.Inicio, Etiqueta: t.Params.Etiqueta, Ruts: len(t.Params.Ruts), Resumen: t.Resumen}
		if t.Fin != nil {
			it.Fin = *t.Fin
		}
		out = append(out, it)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Inicio.After(out[b].Inicio) })
	if out == nil {
		out = []itemHist{}
	}
	writeJSON(w, out)
}

func (s *servidor) apiBorrar(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if r.Method != http.MethodPost || !reID.MatchString(id) {
		httpErr(w, 400, "id inválido")
		return
	}
	if err := os.Remove(filepath.Join(s.dirHist, id+".json")); err != nil {
		httpErr(w, 404, "%v", err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// ---- utilidades ----

func primaryIP() string {
	if c, err := net.Dial("udp", "192.0.2.1:9"); err == nil { // no envía paquetes
		defer c.Close()
		if ua, ok := c.LocalAddr().(*net.UDPAddr); ok && !ua.IP.IsLoopback() {
			return ua.IP.String()
		}
	}
	return ""
}

func abrirNavegador(url string) {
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
	fmt.Println("  No pude abrir el navegador; abre la URL manualmente.")
}

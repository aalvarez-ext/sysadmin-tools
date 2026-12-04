package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Análisis del log del servicio vía SSH: `podman exec <contenedor> tail -n N <log>`.
// Formato esperado (logback de wsinfocomsybase):
//   2026-12-04 12:09:40.326 INFO  InfocomController - IP: … Usuario: u RUT: r Reg: 0 T: 1.012

type SolicitudLog struct {
	Destinos []Destino `json:"destinos"`
	Lineas   int       `json:"lineas"`
	Umbral   float64   `json:"umbral"`
	Usuario  string    `json:"usuario"` // para aislar las consultas de una corrida
	Desde    time.Time `json:"desde"`
	Hasta    time.Time `json:"hasta"`
}

type Conteo struct {
	Clave string `json:"clave"`
	N     int    `json:"n"`
}

type Lenta struct {
	Hora    string  `json:"hora"`
	Usuario string  `json:"usuario"`
	Reg     int     `json:"reg"`
	TMs     float64 `json:"t_ms"`
	Error   bool    `json:"error"`
}

type PuntoMin struct {
	Minuto string  `json:"min"`
	N      int     `json:"n"`
	P50    float64 `json:"p50"`
	P95    float64 `json:"p95"`
	Max    float64 `json:"max"`
	Err    int     `json:"err"`
}

type AnalisisLog struct {
	Nombre    string     `json:"nombre"`
	Error     string     `json:"error,omitempty"`
	Estado    string     `json:"estado"`
	Imagen    string     `json:"imagen"`
	CPU       string     `json:"cpu"`
	Mem       string     `json:"mem"`
	Desde     string     `json:"desde"`
	Hasta     string     `json:"hasta"`
	Lineas    int        `json:"lineas"`
	Consultas int        `json:"consultas"`
	Interno   Stats      `json:"interno"`
	Lentas    []Lenta    `json:"lentas"`
	NLentas   int        `json:"n_lentas"`
	Errores   []Conteo   `json:"errores"`
	Usuarios  []Conteo   `json:"usuarios"`
	Pool      []string   `json:"pool"`
	Serie     []PuntoMin `json:"serie"`
	Corrida   *Stats     `json:"corrida,omitempty"`
	DesfaseS  float64    `json:"desfase_s"` // reloj del contenedor − reloj local
}

var (
	reSSH       = regexp.MustCompile(`^[A-Za-z0-9._@-]+$`)
	reCont      = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	reRuta      = regexp.MustCompile(`^/[A-Za-z0-9._/-]+$`)
	reLinea     = regexp.MustCompile(`^(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d\.\d{3})\s+(\w+)\s+(\S+)\s+-\s+(.*)$`)
	reUsuario   = regexp.MustCompile(`Usuario:\s*(\S+)`)
	reReg       = regexp.MustCompile(`Reg:\s*(\d+)`)
	reT         = regexp.MustCompile(`\bT:\s*([\d.]+)\s*$`)
	reErrCod    = regexp.MustCompile(`Err:\s*(\d+)\s*(.*?)\s*T:`)
	reCamposVar = regexp.MustCompile(`(IP|Usuario|RUT|Reg|T):\s*\S+`)
	reEspacios  = regexp.MustCompile(`\s+`)
)

func (s *servidor) apiLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpErr(w, 405, "POST")
		return
	}
	var q SolicitudLog
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		httpErr(w, 400, "JSON inválido: %v", err)
		return
	}
	q.Lineas = min(max(q.Lineas, 100), 200000)
	if q.Umbral <= 0 {
		q.Umbral = 1000
	}
	out := make([]AnalisisLog, len(q.Destinos))
	var wg sync.WaitGroup
	for i, d := range q.Destinos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = analizarDestino(r.Context(), d, q)
		}()
	}
	wg.Wait()
	writeJSON(w, out)
}

func analizarDestino(ctx context.Context, d Destino, q SolicitudLog) AnalisisLog {
	a := AnalisisLog{Nombre: d.Nombre}
	switch {
	case d.SSH == "" || d.Contenedor == "" || d.Log == "":
		a.Error = "falta SSH, contenedor o ruta del log en este destino"
		return a
	case !reSSH.MatchString(d.SSH) || !reCont.MatchString(d.Contenedor) || !reRuta.MatchString(d.Log):
		a.Error = "SSH, contenedor o ruta del log con caracteres no permitidos"
		return a
	}
	remoto := fmt.Sprintf(`date +%%s.%%N; echo @@@; podman ps -a --filter name='^%[1]s$' --format '{{.Status}}|{{.Image}}'; echo @@@; `+
		`podman stats --no-stream --format '{{.CPUPerc}}|{{.MemUsage}}' %[1]s 2>/dev/null; echo @@@; `+
		`podman exec %[1]s tail -n %[2]d %[3]s`, d.Contenedor, q.Lineas, d.Log)
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", "-o", "LogLevel=ERROR", d.SSH, remoto)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	t0 := time.Now()
	salida, err := cmd.Output()
	partes := strings.SplitN(string(salida), "@@@\n", 4)
	if len(partes) == 4 {
		if rs, e := strconv.ParseFloat(strings.TrimSpace(partes[0]), 64); e == nil {
			// el date remoto corre justo después del handshake SSH: error < ~0,5 s
			a.DesfaseS = rs - float64(t0.UnixNano())/1e9
		}
		partes = partes[1:]
	}
	if len(partes) < 3 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" && err != nil {
			msg = err.Error()
		}
		a.Error = "ssh " + d.SSH + ": " + acortar(msg)
		return a
	}
	if st, img, ok := strings.Cut(strings.TrimSpace(partes[0]), "|"); ok {
		a.Estado, a.Imagen = st, img
	} else {
		a.Estado = "contenedor no encontrado"
	}
	if cpu, mem, ok := strings.Cut(strings.TrimSpace(partes[1]), "|"); ok {
		a.CPU, a.Mem = cpu, mem
	}
	parsearLog(&a, partes[2], q)
	if a.Lineas == 0 && err != nil {
		a.Error = "no pude leer el log: " + acortar(strings.TrimSpace(stderr.String()))
	}
	return a
}

func parsearLog(a *AnalisisLog, texto string, q SolicitudLog) {
	// ventana de la corrida llevada al reloj del contenedor
	desfase := time.Duration(a.DesfaseS * float64(time.Second))
	desde, hasta := q.Desde.Add(desfase-3*time.Second), q.Hasta.Add(desfase+6*time.Second)
	var tiempos, corrida []float64
	errores, usuarios := map[string]int{}, map[string]int{}
	porMin := map[string][]float64{}
	errMin := map[string]int{}
	var lentas []Lenta
	sc := bufio.NewScanner(strings.NewReader(texto))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		ln := sc.Text()
		m := reLinea.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		a.Lineas++
		ts, nivel, logger, msg := m[1], m[2], m[3], m[4]
		if a.Desde == "" {
			a.Desde = ts
		}
		a.Hasta = ts
		minuto := ts[:16]
		if strings.Contains(logger, "Pool") || strings.Contains(msg, "HikariPool") {
			if nivel == "WARN" || nivel == "ERROR" {
				a.Pool = append(a.Pool, ts[11:19]+" "+acortar(msg))
			}
			continue
		}
		if nivel == "ERROR" {
			clave := msg
			if e := reErrCod.FindStringSubmatch(msg); e != nil {
				clave = "Err " + e[1] + ": " + e[2]
			} else {
				clave = strings.TrimSpace(reEspacios.ReplaceAllString(reCamposVar.ReplaceAllString(msg, ""), " "))
			}
			errores[acortar(clave)]++
			errMin[minuto]++
		}
		tm := reT.FindStringSubmatch(msg)
		if tm == nil || !strings.Contains(msg, "Usuario:") {
			continue
		}
		t, _ := strconv.ParseFloat(tm[1], 64)
		t *= 1000
		u := ""
		if um := reUsuario.FindStringSubmatch(msg); um != nil {
			u = um[1]
		}
		reg := 0
		if rm := reReg.FindStringSubmatch(msg); rm != nil {
			reg, _ = strconv.Atoi(rm[1])
		}
		a.Consultas++
		usuarios[u]++
		if nivel != "ERROR" {
			tiempos = append(tiempos, t)
			porMin[minuto] = append(porMin[minuto], t)
		}
		if t >= q.Umbral {
			a.NLentas++
			lentas = append(lentas, Lenta{Hora: ts[11:23], Usuario: u, Reg: reg, TMs: t, Error: nivel == "ERROR"})
		}
		if q.Usuario != "" && u == q.Usuario && nivel != "ERROR" && !q.Desde.IsZero() {
			if lt, err := time.ParseInLocation("2006-01-02 15:04:05.000", ts, time.Local); err == nil &&
				!lt.Before(desde) && !lt.After(hasta) {
				corrida = append(corrida, t)
			}
		}
	}
	a.Interno = calcular(tiempos)
	if len(corrida) > 0 {
		s := calcular(corrida)
		a.Corrida = &s
	}
	sort.Slice(lentas, func(i, j int) bool { return lentas[i].TMs > lentas[j].TMs })
	a.Lentas = lentas[:min(len(lentas), 40)]
	a.Errores = ordenar(errores)
	a.Usuarios = ordenar(usuarios)
	if len(a.Pool) > 50 {
		a.Pool = a.Pool[len(a.Pool)-50:]
	}
	var mins []string
	for k := range porMin {
		mins = append(mins, k)
	}
	for k := range errMin {
		if _, ok := porMin[k]; !ok {
			mins = append(mins, k)
		}
	}
	sort.Strings(mins)
	for _, k := range mins {
		s := calcular(porMin[k])
		a.Serie = append(a.Serie, PuntoMin{Minuto: k, N: s.N, P50: s.P50, P95: s.P95, Max: s.Max, Err: errMin[k]})
	}
}

func ordenar(m map[string]int) []Conteo {
	out := []Conteo{}
	for k, v := range m {
		out = append(out, Conteo{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].N > out[j].N || (out[i].N == out[j].N && out[i].Clave < out[j].Clave)
	})
	return out
}

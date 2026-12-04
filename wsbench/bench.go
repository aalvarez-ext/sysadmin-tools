package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"math"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Medida es el resultado de una petición.
type Medida struct {
	Destino  int       `json:"d"`
	N        int       `json:"n"`
	Inicio   time.Time `json:"ts"`
	Rut      string    `json:"rut,omitempty"`
	DNS      float64   `json:"dns"`
	Conexion float64   `json:"tcp"`
	TLS      float64   `json:"tls"`
	Servidor float64   `json:"srv"` // envío completo → primer byte (Spring + BD), ms
	Descarga float64   `json:"dl"`
	Total    float64   `json:"tot"`
	Reusada  bool      `json:"reu"`
	Status   int       `json:"st"`
	Bytes    int64     `json:"b"`
	Codigo   *int      `json:"cod,omitempty"`  // codigoRetorno de la respuesta, si viene
	Docs     *int      `json:"docs,omitempty"` // totalDocumentos, si viene
	Err      string    `json:"err,omitempty"`
	Cuerpo   string    `json:"-"`
}

func (m Medida) OK() bool { return m.Err == "" }

// Destino a medir. SSH/Contenedor/Log son opcionales (análisis del log del servicio).
type Destino struct {
	Nombre     string `json:"nombre"`
	URL        string `json:"url"`
	SSH        string `json:"ssh,omitempty"`
	Contenedor string `json:"contenedor,omitempty"`
	Log        string `json:"log,omitempty"`
}

// Config describe la petición y cómo validarla.
type Config struct {
	Metodo    string
	Cuerpo    string   // plantilla: {{rut}} se reemplaza por el RUT de turno
	Ruts      []string // se rotan en orden
	Headers   []string // "Nombre: valor" ya resueltos
	Espera    string
	Prohibido string
	CodigosOK []int // si no está vacío, codigoRetorno debe estar aquí
	Timeout   time.Duration
	Cliente   *http.Client
	GuardarR  bool // conservar el cuerpo de la respuesta en Medida.Cuerpo
}

// Plan de ejecución. N = 0 significa sin límite (monitoreo) hasta Duracion o cancelación.
type Plan struct {
	Destinos []Destino
	N, C, W  int
	Pausa    time.Duration
	Duracion time.Duration
}

func nuevoCliente(c int, nueva, inseguro bool, timeout time.Duration) *http.Client {
	tr := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DisableKeepAlives:   nueva,
		MaxIdleConnsPerHost: max(c, 2),
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: inseguro},
	}
	return &http.Client{Transport: tr, Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Ejecutar corre el plan con todos los destinos en paralelo (mismas condiciones)
// y llama a emit por cada medición. Calentamiento: emit con N = -1.
func Ejecutar(ctx context.Context, cfg *Config, p Plan, emit func(Medida)) {
	if p.Duracion > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.Duracion)
		defer cancel()
	}
	var wg sync.WaitGroup
	for di, d := range p.Destinos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < p.W && ctx.Err() == nil; i++ {
				md := medir(ctx, cfg, d.URL, i)
				md.Destino, md.N = di, -1
				emit(md)
			}
			var sig atomic.Int64
			var tw sync.WaitGroup
			for t := 0; t < max(p.C, 1); t++ {
				tw.Add(1)
				go func() {
					defer tw.Done()
					for ctx.Err() == nil {
						i := int(sig.Add(1)) - 1
						if p.N > 0 && i >= p.N {
							return
						}
						md := medir(ctx, cfg, d.URL, i)
						if ctx.Err() != nil && md.Err != "" {
							return // cancelada: no ensuciar la estadística
						}
						md.Destino, md.N = di, i
						emit(md)
						if p.Pausa > 0 {
							select {
							case <-time.After(p.Pausa):
							case <-ctx.Done():
							}
						}
					}
				}()
			}
			tw.Wait()
		}()
	}
	wg.Wait()
}

var (
	reCodigo = regexp.MustCompile(`"codigoRetorno"\s*:\s*(-?\d+)`)
	reGlosa  = regexp.MustCompile(`"glosaRetorno"\s*:\s*"([^"]*)"`)
	reDocs   = regexp.MustCompile(`"totalDocumentos"\s*:\s*(\d+)`)
)

func msf(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func medir(ctx context.Context, cfg *Config, u string, n int) Medida {
	var md Medida
	cuerpo := cfg.Cuerpo
	if len(cfg.Ruts) > 0 {
		md.Rut = cfg.Ruts[n%len(cfg.Ruts)]
		cuerpo = strings.ReplaceAll(cuerpo, "{{rut}}", md.Rut)
	}
	var body io.Reader
	if cuerpo != "" {
		body = strings.NewReader(cuerpo)
	}
	req, err := http.NewRequestWithContext(ctx, cfg.Metodo, u, body)
	if err != nil {
		md.Err = err.Error()
		return md
	}
	for _, h := range cfg.Headers {
		if k, v, ok := strings.Cut(h, ":"); ok {
			req.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}

	var dnsIni, conIni, tlsIni, escrito, primerByte time.Time
	trace := &httptrace.ClientTrace{
		DNSStart:             func(httptrace.DNSStartInfo) { dnsIni = time.Now() },
		DNSDone:              func(httptrace.DNSDoneInfo) { md.DNS = msf(time.Since(dnsIni)) },
		ConnectStart:         func(string, string) { conIni = time.Now() },
		ConnectDone:          func(string, string, error) { md.Conexion = msf(time.Since(conIni)) },
		TLSHandshakeStart:    func() { tlsIni = time.Now() },
		TLSHandshakeDone:     func(tls.ConnectionState, error) { md.TLS = msf(time.Since(tlsIni)) },
		GotConn:              func(i httptrace.GotConnInfo) { md.Reusada = i.Reused },
		WroteRequest:         func(httptrace.WroteRequestInfo) { escrito = time.Now() },
		GotFirstResponseByte: func() { primerByte = time.Now() },
	}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))

	md.Inicio = time.Now()
	resp, err := cfg.Cliente.Do(req)
	if err != nil {
		md.Total = msf(time.Since(md.Inicio))
		md.Err = acortar(err.Error())
		return md
	}
	var buf bytes.Buffer
	nb, err := io.Copy(&buf, io.LimitReader(resp.Body, 32<<20))
	resp.Body.Close()
	fin := time.Now()
	md.Total = msf(fin.Sub(md.Inicio))
	md.Status = resp.StatusCode
	md.Bytes = nb
	if !escrito.IsZero() && !primerByte.IsZero() {
		md.Servidor = msf(primerByte.Sub(escrito))
		md.Descarga = msf(fin.Sub(primerByte))
	}
	s := buf.String()
	if m := reCodigo.FindStringSubmatch(s); m != nil {
		c, _ := strconv.Atoi(m[1])
		md.Codigo = &c
	}
	if m := reDocs.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		md.Docs = &d
	}
	switch {
	case err != nil:
		md.Err = "lectura: " + acortar(err.Error())
	case resp.StatusCode >= 400:
		md.Err = "HTTP " + strconv.Itoa(resp.StatusCode)
	case len(cfg.CodigosOK) > 0 && (md.Codigo == nil || !contiene(cfg.CodigosOK, *md.Codigo)):
		if md.Codigo == nil {
			md.Err = "respuesta sin codigoRetorno"
		} else {
			md.Err = "codigoRetorno " + strconv.Itoa(*md.Codigo)
			if g := reGlosa.FindStringSubmatch(s); g != nil {
				md.Err += ": " + acortar(g[1])
			}
		}
	case cfg.Espera != "" && !strings.Contains(s, cfg.Espera):
		md.Err = "respuesta sin «" + cfg.Espera + "»"
	case cfg.Prohibido != "" && strings.Contains(s, cfg.Prohibido):
		md.Err = "respuesta con «" + cfg.Prohibido + "»"
	}
	if cfg.GuardarR {
		md.Cuerpo = s
	}
	return md
}

func contiene(l []int, v int) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func parseCodigos(s string) []int {
	var r []int
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if v, err := strconv.Atoi(p); err == nil {
			r = append(r, v)
		}
	}
	return r
}

func acortar(s string) string {
	if len(s) > 140 {
		return s[:140] + "…"
	}
	return s
}

// Stats resume una serie en ms.
type Stats struct {
	N    int     `json:"n"`
	Min  float64 `json:"min"`
	Prom float64 `json:"prom"`
	P50  float64 `json:"p50"`
	P90  float64 `json:"p90"`
	P95  float64 `json:"p95"`
	P99  float64 `json:"p99"`
	Max  float64 `json:"max"`
	Desv float64 `json:"desv"`
}

func percentil(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	i := int(math.Ceil(p/100*float64(len(v)))) - 1
	return v[max(i, 0)]
}

func calcular(in []float64) Stats {
	s := Stats{N: len(in)}
	if len(in) == 0 {
		return s
	}
	v := append([]float64(nil), in...)
	sort.Float64s(v)
	var sum float64
	for _, x := range v {
		sum += x
	}
	s.Prom = sum / float64(len(v))
	for _, x := range v {
		s.Desv += (x - s.Prom) * (x - s.Prom)
	}
	s.Desv = math.Sqrt(s.Desv / float64(len(v)))
	s.Min, s.Max = v[0], v[len(v)-1]
	s.P50, s.P90, s.P95, s.P99 = percentil(v, 50), percentil(v, 90), percentil(v, 95), percentil(v, 99)
	return s
}

// Resumen por destino (solo mediciones, sin calentamiento).
type Resumen struct {
	Destino  string         `json:"destino"`
	Total    Stats          `json:"total"`
	Servidor Stats          `json:"servidor"`
	Peticion int            `json:"peticiones"`
	OK       int            `json:"ok"`
	Errores  map[string]int `json:"errores"`
	Lentas   int            `json:"lentas"`
	Duracion float64        `json:"duracion_s"`
	PetSeg   float64        `json:"pet_s"`
}

func resumir(nombre string, ms []Medida, umbral float64) Resumen {
	r := Resumen{Destino: nombre, Errores: map[string]int{}}
	var tot, srv []float64
	var ini, fin time.Time
	n := 0
	for _, m := range ms {
		if m.N < 0 {
			continue
		}
		n++
		if ini.IsZero() || m.Inicio.Before(ini) {
			ini = m.Inicio
		}
		if e := m.Inicio.Add(time.Duration(m.Total * float64(time.Millisecond))); e.After(fin) {
			fin = e
		}
		if m.OK() {
			tot = append(tot, m.Total)
			srv = append(srv, m.Servidor)
			if umbral > 0 && m.Total >= umbral {
				r.Lentas++
			}
		} else {
			r.Errores[m.Err]++
		}
	}
	r.OK = len(tot)
	r.Total, r.Servidor = calcular(tot), calcular(srv)
	r.Peticion = n
	if d := fin.Sub(ini).Seconds(); d > 0 {
		r.Duracion, r.PetSeg = d, float64(n)/d
	}
	return r
}

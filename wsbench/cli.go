// wsbench: mide el tiempo de respuesta de un servicio HTTP (p. ej. wsinfocomsybase,
// Spring Boot en podman). Separa conexión, tiempo de servidor (procesamiento +
// consulta a BD hasta el primer byte) y descarga, y resume por destino.
//
//	wsbench            abre la interfaz web
//	wsbench web ...    ídem, con opciones (-p, -listen, -no-open)
//	wsbench -u URL ... modo terminal
package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"net/url"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Tema "Unidad 01"
const (
	cR   = "\x1b[0m"
	cB   = "\x1b[1m"
	cDim = "\x1b[38;2;90;72;117m"
	cMor = "\x1b[38;2;163;92;255m"
	cVer = "\x1b[38;2;141;255;58m"
	cCia = "\x1b[38;2;62;232;196m"
	cNar = "\x1b[38;2;255;176;0m"
	cRoj = "\x1b[38;2;255;79;109m"
	cTxt = "\x1b[38;2;215;203;232m"
)

type lista []string

func (l *lista) String() string     { return strings.Join(*l, ",") }
func (l *lista) Set(v string) error { *l = append(*l, v); return nil }

func main() {
	if len(os.Args) == 1 || os.Args[1] == "web" {
		mainWeb(os.Args[min(2, len(os.Args)):])
		return
	}
	mainCLI()
}

func mainCLI() {
	var urls, headers lista
	flag.Var(&urls, "u", "URL a medir (repetible; todos los destinos se miden en paralelo)")
	flag.Var(&headers, "H", `cabecera "Nombre: valor" (repetible; ${VAR} se expande)`)
	metodo := flag.String("X", "", "método HTTP (por defecto GET, o POST si hay cuerpo)")
	datos := flag.String("d", "", "cuerpo de la petición; @archivo lee de archivo; {{rut}} se reemplaza")
	ruts := flag.String("ruts", "", "RUTs separados por coma, se rotan en {{rut}}")
	soap := flag.String("soap", "", "SOAPAction: agrega Content-Type text/xml y la cabecera SOAPAction")
	n := flag.Int("n", 20, "peticiones por destino (0 = sin límite, hasta Ctrl+C o -dur)")
	c := flag.Int("c", 1, "peticiones concurrentes por destino")
	w := flag.Int("w", 2, "peticiones de calentamiento (no cuentan)")
	intervalo := flag.Duration("i", 0, "pausa entre peticiones de cada trabajador (p. ej. 30s)")
	dur := flag.Duration("dur", 0, "duración máxima (p. ej. 2h)")
	timeout := flag.Duration("t", 30*time.Second, "timeout por petición")
	nuevaConn := flag.Bool("nueva", false, "abrir conexión TCP nueva en cada petición (sin keep-alive)")
	inseguro := flag.Bool("k", false, "no validar certificado TLS")
	espera := flag.String("e", "", "texto que debe aparecer en la respuesta")
	prohibido := flag.String("ne", "", "texto que NO debe aparecer en la respuesta")
	codigos := flag.String("ok", "", `codigoRetorno aceptados, p. ej. "0,1" (wsinfocomsybase)`)
	umbral := flag.Float64("lenta", 1000, "umbral en ms para marcar una petición como lenta")
	csvPath := flag.String("csv", "", "guardar cada medición en este CSV")
	verboso := flag.Bool("v", true, "mostrar cada petición")
	ver := flag.Bool("r", false, "mostrar la primera respuesta (hasta 2 KB)")
	flag.Usage = ayuda
	flag.Parse()
	urls = append(urls, flag.Args()...)
	if len(urls) == 0 {
		ayuda()
		os.Exit(2)
	}

	cuerpo := *datos
	if strings.HasPrefix(cuerpo, "@") {
		b, err := os.ReadFile(cuerpo[1:])
		if err != nil {
			fatal("no pude leer el cuerpo: %v", err)
		}
		cuerpo = string(b)
	}
	var hs []string
	for _, h := range headers {
		hs = append(hs, os.ExpandEnv(h)) // la clave no queda en el historial ni en ps
	}
	hs = completarHeaders(hs, cuerpo, *soap)
	m := *metodo
	if m == "" {
		m = "GET"
		if cuerpo != "" {
			m = "POST"
		}
	}
	cfg := &Config{
		Metodo: m, Cuerpo: cuerpo, Headers: hs, Espera: *espera, Prohibido: *prohibido,
		CodigosOK: parseCodigos(*codigos), Timeout: *timeout, GuardarR: *ver,
		Cliente: nuevoCliente(*c, *nuevaConn, *inseguro, *timeout),
	}
	for _, r := range strings.Split(*ruts, ",") {
		if r = strings.TrimSpace(r); r != "" {
			cfg.Ruts = append(cfg.Ruts, r)
		}
	}
	plan := Plan{N: *n, C: *c, W: *w, Pausa: *intervalo, Duracion: *dur}
	for _, u := range urls {
		plan.Destinos = append(plan.Destinos, Destino{Nombre: nombreCorto(u), URL: u})
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	lim := strconv.Itoa(*n)
	if *n == 0 {
		lim = "∞"
	}
	fmt.Printf("%s%swsbench%s %s%s · %s peticiones × %d destino(s) · concurrencia %d · calentamiento %d · %s%s\n",
		cB, cMor, cR, cDim, m, lim, len(urls), *c, *w, conexionTxt(*nuevaConn), cR)
	for i, d := range plan.Destinos {
		fmt.Printf("  %s%s[%d]%s %s\n", cB, colorDestino(i), i+1, cR, d.URL)
	}

	var mu sync.Mutex
	todas := make([][]Medida, len(urls))
	mostrada := false
	Ejecutar(ctx, cfg, plan, func(md Medida) {
		mu.Lock()
		defer mu.Unlock()
		if *ver && !mostrada && md.Status > 0 {
			mostrada = true
			s := md.Cuerpo
			if len(s) > 2048 {
				s = s[:2048] + "…"
			}
			fmt.Printf("  %s── respuesta (HTTP %d, %d bytes) ──%s\n%s%s%s\n", cDim, md.Status, md.Bytes, cR, cTxt, s, cR)
		}
		md.Cuerpo = ""
		todas[md.Destino] = append(todas[md.Destino], md)
		if md.N < 0 {
			fmt.Printf("  %s%s[%d]%s %scalentamiento: %s%s\n", cB, colorDestino(md.Destino), md.Destino+1, cR, cDim, resumenLinea(md, *umbral), cR)
		} else if *verboso {
			fmt.Printf("  %s%s[%d]%s %s#%-4d%s %s\n", cB, colorDestino(md.Destino), md.Destino+1, cR, cDim, md.N+1, cR, resumenLinea(md, *umbral))
		}
	})

	fmt.Printf("\n%s%sResumen%s %s(ms · servidor = envío→primer byte: Spring + BD)%s\n", cB, cMor, cR, cDim, cR)
	for i, ms := range todas {
		sort.Slice(ms, func(a, b int) bool { return ms[a].N < ms[b].N })
		resumenCLI(i, plan.Destinos[i].URL, ms, *umbral)
	}
	if len(todas) > 1 {
		comparar(plan.Destinos, todas, *umbral)
	}
	if *csvPath != "" {
		f, err := os.Create(*csvPath)
		if err != nil {
			fatal("CSV: %v", err)
		}
		if err := escribirCSV(f, plan.Destinos, todas); err != nil {
			fatal("CSV: %v", err)
		}
		f.Close()
		fmt.Printf("\n%sCSV guardado en %s%s\n", cDim, *csvPath, cR)
	}
}

func completarHeaders(hs []string, cuerpo, soap string) []string {
	if soap != "" {
		return append([]string{"Content-Type: text/xml; charset=utf-8", "SOAPAction: " + soap}, hs...)
	}
	if cuerpo != "" && !tieneHeader(hs, "content-type") {
		ct := "application/json"
		if strings.HasPrefix(strings.TrimSpace(cuerpo), "<") {
			ct = "text/xml; charset=utf-8"
		}
		hs = append(hs, "Content-Type: "+ct)
	}
	return hs
}

func nombreCorto(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return p.Host
	}
	return u
}

func colorDestino(i int) string {
	return []string{cVer, cCia, cNar, cMor, cRoj}[i%5]
}

func conexionTxt(nueva bool) string {
	if nueva {
		return "conexión nueva por petición"
	}
	return "keep-alive"
}

func tieneHeader(h []string, nombre string) bool {
	for _, x := range h {
		if k, _, ok := strings.Cut(x, ":"); ok && strings.EqualFold(strings.TrimSpace(k), nombre) {
			return true
		}
	}
	return false
}

func resumenLinea(m Medida, umbral float64) string {
	if !m.OK() && m.Status == 0 {
		return fmt.Sprintf("%s✗ %s%s %s(%.1f ms)%s", cRoj, m.Err, cR, cDim, m.Total, cR)
	}
	marca := cVer + "✓"
	if !m.OK() {
		marca = cRoj + "✗ " + m.Err
	}
	con := "reusada"
	if !m.Reusada {
		con = fmt.Sprintf("dns %.1f · tcp %.1f", m.DNS, m.Conexion)
		if m.TLS > 0 {
			con += fmt.Sprintf(" · tls %.1f", m.TLS)
		}
	}
	extra := ""
	if m.Codigo != nil {
		extra += fmt.Sprintf(" · cód %d", *m.Codigo)
	}
	if m.Docs != nil {
		extra += fmt.Sprintf(" · %d docs", *m.Docs)
	}
	return fmt.Sprintf("%s%s %s%8.1f ms%s  %sservidor %.1f · descarga %.1f · %s · %d B · HTTP %d%s%s",
		marca, cR, colorTiempo(m.Total, umbral), m.Total, cR, cDim, m.Servidor, m.Descarga, con, m.Bytes, m.Status, extra, cR)
}

func colorTiempo(ms, umbral float64) string {
	switch {
	case ms >= umbral:
		return cRoj
	case ms >= umbral/3:
		return cNar
	}
	return cVer
}

func resumenCLI(i int, nombre string, ms []Medida, umbral float64) {
	r := resumir(nombre, ms, umbral)
	if r.Peticion == 0 {
		return
	}
	fmt.Printf("\n%s%s[%d] %s%s\n", cB, colorDestino(i), i+1, nombre, cR)
	okColor := cVer
	if len(r.Errores) > 0 {
		okColor = cNar
	}
	fmt.Printf("  %sok %d/%d%s  %s· %.1f s · %.2f pet/s · lentas (≥%.0f ms): %d%s\n", okColor, r.OK, r.Peticion, cR, cDim, r.Duracion, r.PetSeg, umbral, r.Lentas, cR)
	if r.OK > 0 {
		fmt.Printf("  %s%-9s %8s %8s %8s %8s %8s %8s %8s %8s%s\n", cDim, "", "mín", "prom", "p50", "p90", "p95", "p99", "máx", "desv", cR)
		fila("total", r.Total)
		fila("servidor", r.Servidor)
		var tot []float64
		for _, m := range ms {
			if m.N >= 0 && m.OK() {
				tot = append(tot, m.Total)
			}
		}
		histograma(tot)
	}
	for e, k := range r.Errores {
		fmt.Printf("  %s✗ %d× %s%s\n", cRoj, k, e, cR)
	}
}

func fila(nombre string, s Stats) {
	fmt.Printf("  %s%-9s%s %8.1f %8.1f %s%8.1f%s %8.1f %s%8.1f%s %8.1f %8.1f %8.1f\n",
		cTxt, nombre, cR, s.Min, s.Prom, cB, s.P50, cR, s.P90, cB, s.P95, cR, s.P99, s.Max, s.Desv)
}

func histograma(v []float64) {
	if len(v) < 5 {
		return
	}
	sort.Float64s(v)
	lo, hi := v[0], v[len(v)-1]
	if hi-lo < 1 {
		return
	}
	const cajas = 8
	cnt := make([]int, cajas)
	for _, x := range v {
		cnt[min(int((x-lo)/(hi-lo)*cajas), cajas-1)]++
	}
	maxc := 0
	for _, k := range cnt {
		maxc = max(maxc, k)
	}
	paso := (hi - lo) / cajas
	for i, k := range cnt {
		barra := strings.Repeat("█", int(math.Round(float64(k)/float64(maxc)*30)))
		fmt.Printf("  %s%8.1f–%-8.1f%s %s%s%s %s%d%s\n", cDim, lo+paso*float64(i), lo+paso*float64(i+1), cR, cMor, barra, cR, cDim, k, cR)
	}
}

func comparar(ds []Destino, todas [][]Medida, umbral float64) {
	fmt.Printf("\n%s%sComparación p50 / p95 total (ms)%s\n", cB, cMor, cR)
	mejor := math.MaxFloat64
	rs := make([]Resumen, len(todas))
	for i, ms := range todas {
		rs[i] = resumir(ds[i].URL, ms, umbral)
		if rs[i].OK > 0 && rs[i].Total.P50 < mejor {
			mejor = rs[i].Total.P50
		}
	}
	for i, r := range rs {
		if r.OK == 0 {
			continue
		}
		dif := ""
		if r.Total.P50 != mejor {
			dif = fmt.Sprintf(" %s(+%.0f%%)%s", cNar, (r.Total.P50/mejor-1)*100, cR)
		}
		fmt.Printf("  %8.1f / %-8.1f %s%s[%d]%s %s%s\n", r.Total.P50, r.Total.P95, cB, colorDestino(i), i+1, cR, ds[i].URL, dif)
	}
}

func escribirCSV(f *os.File, ds []Destino, todas [][]Medida) error {
	w := csv.NewWriter(f)
	w.Write([]string{"destino", "url", "n", "inicio", "rut", "dns_ms", "tcp_ms", "tls_ms", "servidor_ms", "descarga_ms", "total_ms", "reusada", "status", "bytes", "codigo", "docs", "error"})
	f3 := func(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }
	opt := func(p *int) string {
		if p == nil {
			return ""
		}
		return strconv.Itoa(*p)
	}
	for i, ms := range todas {
		for _, m := range ms {
			if m.N < 0 {
				continue
			}
			w.Write([]string{ds[i].Nombre, ds[i].URL, strconv.Itoa(m.N + 1), m.Inicio.Format(time.RFC3339Nano), m.Rut,
				f3(m.DNS), f3(m.Conexion), f3(m.TLS), f3(m.Servidor), f3(m.Descarga), f3(m.Total),
				strconv.FormatBool(m.Reusada), strconv.Itoa(m.Status), strconv.FormatInt(m.Bytes, 10), opt(m.Codigo), opt(m.Docs), m.Err})
		}
	}
	w.Flush()
	return w.Error()
}

func fatal(f string, a ...any) {
	fmt.Fprintf(os.Stderr, cRoj+"wsbench: "+f+cR+"\n", a...)
	os.Exit(1)
}

func ayuda() {
	fmt.Fprintf(os.Stderr, `%s%swsbench%s — tiempo de respuesta de un servicio HTTP/SOAP

%sUso:%s
  wsbench                         abre la interfaz web en el navegador
  wsbench web [-p 8091] [-no-open] [-listen 127.0.0.1]
  wsbench [opciones] -u URL [-u URL2 ...]   modo terminal

%sEjemplos (wsinfocomsybase, puerto 10011 en ptest1/ptest2):%s
  read -rs WS_PASS; export WS_PASS
  wsbench -n 50 -ok 0,1 -ruts 11111111-1 -d '{"rutAfectado":"{{rut}}"}' \
    -H 'codUsuario: USUARIO' -H 'pasUsuario: ${WS_PASS}' \
    -u http://192.168.221.61:10011/rest/consulta \
    -u http://192.168.221.62:10011/rest/consulta

  # monitoreo: una consulta cada 30 s durante 2 h, marcar lentas sobre 500 ms
  wsbench -n 0 -i 30s -dur 2h -lenta 500 -csv monitoreo.csv ...

  # SOAP
  wsbench -soap "urn:consultar" -d @peticion.xml -u http://host:puerto/ws

%sOpciones:%s
`, cB, cMor, cR, cB, cR, cB, cR, cB, cR)
	flag.PrintDefaults()
	fmt.Fprintf(os.Stderr, `
%sTiempos:%s total = DNS + TCP + TLS + servidor + descarga.
  servidor = desde que se terminó de enviar la petición hasta el primer byte
  de respuesta: es el tiempo de Spring Boot + la consulta a la base de datos.
`, cB, cR)
}

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const scriptInfo = `
[ -r /etc/os-release ] && . /etc/os-release
echo "os=${PRETTY_NAME:-$(uname -s)}"
echo "host=$(hostname)"
echo "kernel=$(uname -r)"
echo "up=$(uptime -p 2>/dev/null | sed 's/^up //')"
echo "load=$(cut -d' ' -f1-3 /proc/loadavg)"
echo "cpus=$(nproc 2>/dev/null || grep -c ^processor /proc/cpuinfo)"
awk '/MemTotal/{t=$2}/MemAvailable/{a=$2}END{printf "mem=%d %d\n",t,t-a}' /proc/meminfo
df -P / | awk 'NR==2{print "disk=" $2 " " $3 " " $5}'
echo "users=$(who | wc -l)"
echo "last=$(last -n 1 -w 2>/dev/null | head -1)"
`

// Info remota de un servidor (clave=valor).
type Info map[string]string

func infoCache(alias string) string { return filepath.Join(cacheDir(), "info-"+alias+".txt") }

// FetchInfo consulta al servidor por ssh sin contraseña (BatchMode). Usa un
// caché de 2 minutos para que el preview sea instantáneo.
func FetchInfo(alias string, fresh bool) (Info, bool) {
	cp := infoCache(alias)
	if st, err := os.Stat(cp); err == nil && !fresh && time.Since(st.ModTime()) < 2*time.Minute {
		b, _ := os.ReadFile(cp)
		return parseInfo(string(b)), len(b) > 0
	}
	c := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=3", "-o", "LogLevel=ERROR", alias, "sh -s")
	c.Stdin = strings.NewReader(scriptInfo)
	out, err := c.Output()
	os.MkdirAll(cacheDir(), 0o700)
	if err != nil || len(out) == 0 {
		os.WriteFile(cp, nil, 0o600) // evita reintentar en cada movimiento del cursor
		return nil, false
	}
	os.WriteFile(cp, out, 0o600)
	return parseInfo(string(out)), true
}

func parseInfo(s string) Info {
	i := Info{}
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			i[k] = strings.TrimSpace(v)
		}
	}
	return i
}

// Gauge dibuja una barra ▰▰▰▱▱ coloreada según el porcentaje.
func Gauge(pct, width int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	c := cVer
	switch {
	case pct >= 85:
		c = cRoj
	case pct >= 60:
		c = cNar
	}
	n := (pct*width + 50) / 100
	return c + strings.Repeat("▰", n) + cDim + strings.Repeat("▱", width-n) + cR
}

func gb(kb int64) string { return fmt.Sprintf("%.1f GB", float64(kb)/1048576) }

func nums(s string) []int64 {
	var out []int64
	for _, f := range strings.Fields(s) {
		n, _ := strconv.ParseInt(strings.TrimSuffix(f, "%"), 10, 64)
		out = append(out, n)
	}
	return out
}

// RenderInfo imprime el bloque de telemetría remota del preview.
func RenderInfo(i Info, linea func(k, v string)) {
	linea("SISTEMA", cTxt+i["os"]+cR)
	linea("KERNEL", cTxt+i["kernel"]+cDim+"  ·  "+cTxt+i["host"]+cR)
	linea("UPTIME", cCia+i["up"]+cR)
	cpus := int64(1)
	if n := nums(i["cpus"]); len(n) > 0 && n[0] > 0 {
		cpus = n[0]
	}
	if f := strings.Fields(i["load"]); len(f) >= 1 {
		l, _ := strconv.ParseFloat(f[0], 64)
		linea("CARGA", fmt.Sprintf("%s %s%s  %s(%d CPU)%s", Gauge(int(l*100/float64(cpus)), 12), cTxt, i["load"], cDim, cpus, cR))
	}
	if m := nums(i["mem"]); len(m) == 2 && m[0] > 0 {
		linea("MEMORIA", fmt.Sprintf("%s %s%s / %s%s", Gauge(int(m[1]*100/m[0]), 12), cTxt, gb(m[1]), gb(m[0]), cR))
	}
	if d := nums(i["disk"]); len(d) == 3 {
		linea("DISCO /", fmt.Sprintf("%s %s%s / %s%s", Gauge(int(d[2]), 12), cTxt, gb(d[1]), gb(d[0]), cR))
	}
	linea("ABIERTAS", cMor+i["users"]+cTxt+" sesiones de usuario"+cR)
	if l := i["last"]; l != "" {
		f := strings.Fields(l)
		if len(f) > 2 {
			linea("ÚLT.LOGIN", cDim+strings.Join(f[:min(len(f), 8)], " ")+cR)
		}
	}
}

// Huella de la clave del servidor guardada en known_hosts (si existe).
func Huella(s Server) string {
	h := s.Host
	if s.Port != "22" {
		h = "[" + h + "]:" + s.Port
	}
	out, err := exec.Command("ssh-keygen", "-l", "-F", h).Output()
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(out), "\n") {
		if f := strings.Fields(l); len(f) >= 4 && !strings.HasPrefix(l, "#") {
			return f[3] + " " + strings.Trim(f[len(f)-1], "()")
		}
	}
	return ""
}

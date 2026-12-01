// s-panel (Go): panel de control SSH. Lee ~/.ssh/config, sondea los servidores
// en paralelo, agrega hosts nuevos y configura el acceso sin contraseña.
package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Tema "Unidad 01"
const (
	cR    = "\x1b[0m"
	cB    = "\x1b[1m"
	cRev  = "\x1b[7m"
	cDim  = "\x1b[38;2;90;72;117m"
	cMor  = "\x1b[38;2;163;92;255m"
	cMorC = "\x1b[38;2;199;155;255m"
	cVer  = "\x1b[38;2;141;255;58m"
	cCia  = "\x1b[38;2;62;232;196m"
	cNar  = "\x1b[38;2;255;176;0m"
	cRoj  = "\x1b[38;2;255;79;109m"
	cTxt  = "\x1b[38;2;215;203;232m"
)

func colorEntorno(e string) string {
	switch e {
	case "PROD":
		return cRoj
	case "TEST":
		return cNar
	case "DESA":
		return cVer
	}
	return cDim
}

func B(s string) string { return cB + s }

func destino(s Server) string {
	d := s.User + "@" + s.Host
	if s.Port != "22" {
		d += ":" + s.Port
	}
	return d
}

func estadoCorto(e *Estado) string {
	switch {
	case e == nil:
		return cDim + "·····" + cR
	case !e.Up:
		return cRoj + "○ ---" + cR
	case e.MS < 0:
		return cDim + "·····" + cR
	}
	return fmt.Sprintf("%s● %s%dms%s", cVer, cDim, e.MS, cR)
}

// listFilas imprime una fila por IP (las sesiones de una misma IP se agrupan),
// con estado si probe, ordenadas por último acceso.
func listFilas(probe bool) {
	hist := LoadHistory()
	grupos := Agrupar(LoadServers())
	// DESA → TEST → PROD → sin clasificar; dentro de cada entorno, lo usado hace poco primero
	orden := map[string]int{"DESA": 0, "TEST": 1, "PROD": 2}
	rango := func(g Grupo) int {
		if r, ok := orden[g.Rep.Entorno()]; ok {
			return r
		}
		return 3
	}
	sort.SliceStable(grupos, func(i, j int) bool {
		if ri, rj := rango(grupos[i]), rango(grupos[j]); ri != rj {
			return ri < rj
		}
		return grupos[i].Ultimo(hist).After(grupos[j].Ultimo(hist))
	})
	var est []Estado
	if probe {
		reps := make([]Server, len(grupos))
		for i, g := range grupos {
			reps[i] = g.Rep
		}
		est = ProbeAll(reps, 700*time.Millisecond)
		SaveStatus(reps, est)
	} else if cache := LoadStatus(); len(cache) > 0 {
		// sin sonda: último estado conocido, al instante
		est = make([]Estado, len(grupos))
		for i, g := range grupos {
			e, ok := cache[clave(g.Rep)]
			if !ok {
				e = Estado{Up: true, MS: -1}
			}
			est[i] = e
		}
		probe = true
	}
	for i, g := range grupos {
		s := g.Rep
		env := s.Entorno()
		c := colorEntorno(env)
		var e *Estado
		if probe {
			e = &est[i]
		}
		last := g.Ultimo(hist)
		ult := cDim + fmt.Sprintf("%-6s", HaceCorto(last)) + cR
		if !last.IsZero() && time.Since(last) < 24*time.Hour {
			ult = cCia + fmt.Sprintf("%-6s", HaceCorto(last)) + cR
		}
		sesiones := cMorC + s.User + cR
		if n := len(g.Sesions); n > 1 {
			sesiones = cNar + cRev + cB + " " + strconv.Itoa(n) + " " + cR + " " + cMorC + strings.Join(g.Usuarios(), cMor+" · "+cMorC) + cR
		}
		// el alias de todas las sesiones queda visible (y buscable)
		var nombres []string
		for _, x := range g.Sesions {
			nombres = append(nombres, x.Alias)
			nombres = append(nombres, x.Otros...)
		}
		fmt.Printf("%s\t%s▐%s%s %-4s %s%s▌%s %s %s%-9s%s %s%-15s%s %s %s %s%s%s\n",
			s.Alias, c, cRev, cB, env, cR, c, cR,
			padVis(estadoCorto(e), 9), cB+cTxt, s.Alias, cR, cCia, s.Host, cR, padVis(sesiones, 30), ult, cDim, strings.Join(nombres[1:], " "), cR)
	}
}

// padVis rellena con espacios según el largo visible (sin secuencias ANSI).
func padVis(s string, n int) string {
	vis, esc := 0, false
	for _, r := range s {
		switch {
		case r == 0x1b:
			esc = true
		case esc && r == 'm':
			esc = false
		case !esc:
			vis++
		}
	}
	if vis < n {
		return s + strings.Repeat(" ", n-vis)
	}
	return s
}

func preview(name string) {
	servers := LoadServers()
	s, ok := Find(servers, name)
	if !ok {
		return
	}
	env := s.Entorno()
	c := colorEntorno(env)
	nombre := map[string]string{"PROD": "PRODUCCIÓN", "TEST": "PRUEBAS", "DESA": "DESARROLLO"}[env]
	if nombre == "" {
		nombre = "SIN CLASIFICAR"
	}
	otros := "—"
	if len(s.Otros) > 0 {
		otros = strings.Join(s.Otros, " ")
	}
	clave := "agente / contraseña"
	if s.Key != "" {
		clave = s.Key
	} else if _, err := os.Stat(clavePath()); err == nil {
		clave = "~/.ssh/id_ed25519"
	}
	linea := func(k, v string) { fmt.Printf("  %s%-10s%s %s\n", cDim, k, cR, v) }
	fmt.Printf("\n  %s%s%s %s·%s %s%s%s\n", cB+cVer, s.Alias, cR, cDim, cR, cMorC, otros, cR)
	fmt.Printf("  %s%s%s\n\n", cDim, strings.Repeat("━", 36), cR)
	linea("ENTORNO", c+cB+"■ "+nombre+cR)
	if g, ok := GrupoDe(s.Alias); ok && len(g.Sesions) > 1 {
		hist := LoadHistory()
		linea("CUENTAS", cNar+B(strconv.Itoa(len(g.Sesions)))+cTxt+" en esta IP"+cR)
		for _, x := range g.Sesions {
			fmt.Printf("  %s%-10s%s %s▸ %s%-14s%s %s%s%s\n", cDim, "", cR, cMor, cTxt, x.User, cR, cDim, x.Alias+" · "+Hace(hist[x.Alias].Last), cR)
		}
	} else {
		linea("USUARIO", cMor+s.User+cR)
	}
	linea("DESTINO", cCia+s.Host+cR+cDim+":"+s.Port+cR)
	linea("CLAVE", cTxt+clave+cR)
	if h := Huella(s); h != "" {
		linea("HUELLA", cDim+h+cR)
	}
	u := LoadHistory()[s.Alias]
	if u.Count > 0 {
		linea("USO", fmt.Sprintf("%s%d %s %s· %s%s", cTxt, u.Count, map[bool]string{true: "conexión", false: "conexiones"}[u.Count == 1], cDim, Hace(u.Last), cR))
	} else {
		linea("USO", cDim+"sin conexiones registradas"+cR)
	}
	e := Probe(s, 700*time.Millisecond)
	if !e.Up {
		linea("ESTADO", fmt.Sprintf("%s%s○ SIN RESPUESTA%s %s(puerto %s)%s", cRoj, cB, cR, cDim, s.Port, cR))
	} else {
		n := 1
		switch {
		case e.MS < 20:
			n = 5
		case e.MS < 60:
			n = 4
		case e.MS < 150:
			n = 3
		case e.MS < 400:
			n = 2
		}
		var barras strings.Builder
		for i := 1; i <= 5; i++ {
			if i <= n {
				barras.WriteString(cVer + "▮")
			} else {
				barras.WriteString(cDim + "▯")
			}
		}
		linea("ESTADO", fmt.Sprintf("%s%s● EN LÍNEA%s  %s%s %s%d ms%s", cVer, cB, cR, barras.String(), cR, cDim, e.MS, cR))
		if info, okk := FetchInfo(s.Alias, false); okk {
			linea("ACCESO", cVer+"● sin contraseña"+cR)
			fmt.Printf("\n  %s── SISTEMA REMOTO %s%s\n", cMor, strings.Repeat("─", 19), cR)
			RenderInfo(info, linea)
		} else {
			linea("ACCESO", cNar+"○ pide contraseña"+cDim+"  (Ctrl-K)"+cR)
		}
	}
	if env == "PROD" {
		fmt.Printf("\n  %s%s▲ ZONA DE PRODUCCIÓN ▲%s\n  %sRevisa dos veces antes de ejecutar.%s\n", cRoj, cB, cR, cDim, cR)
	}
}

// conectar abre ssh; si existe ~/.config/ssh-remote/bashrc lo carga en el
// servidor (colores) sin instalar nada allí.
func conectar(alias string) {
	h, _ := os.UserHomeDir()
	args := []string{"ssh"}
	if rc, err := os.ReadFile(filepath.Join(h, ".config/ssh-remote/bashrc")); err == nil {
		b64 := base64.StdEncoding.EncodeToString(rc)
		args = append(args, "-t", alias,
			"if command -v bash >/dev/null 2>&1 && command -v base64 >/dev/null 2>&1; then exec bash -c 'exec bash --rcfile <(printf %s "+b64+" | base64 -d) -i'; else exec \"${SHELL:-/bin/sh}\" -l; fi")
	} else {
		args = append(args, alias)
	}
	Record(alias)
	tmux := os.Getenv("TMUX") != ""
	if tmux {
		exec.Command("tmux", "rename-window", alias).Run()
	}
	c := exec.Command(args[0], args[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	c.Run()
	if tmux {
		exec.Command("tmux", "set-window-option", "automatic-rename", "on").Run()
	}
}

// panel: fzf como interfaz; Go aporta los datos (con estado en vivo).
func panel(query string) {
	self, _ := os.Executable()
	servers := LoadServers()
	prod := 0
	for _, s := range servers {
		if s.Entorno() == "PROD" {
			prod++
		}
	}
	tecla := func(k, d string) string { return cVer + cB + k + cR + " " + cMor + d + cR }
	grupos := Agrupar(servers)
	// ancho útil de la lista (≈58% de la terminal) para repartir las opciones en columnas
	ancho := anchoLista()
	teclas := []string{
		tecla("ENTER", "conectar"), tecla("TAB", "marcar"), tecla("^X", "ejecutar"),
		tecla("^N", "nuevo"), tecla("^D", "borrar"), tecla("^K", "clave"),
		tecla("^F", "sftp"), tecla("^L", "telemetría"), tecla("^R", "refrescar"),
		tecla("^Y", "copiar IP"),
	}
	const cols = 3
	cw := ancho / cols
	var filas []string
	for i := 0; i < len(teclas); i += cols {
		fin := min(i+cols, len(teclas))
		var sb strings.Builder
		for _, t := range teclas[i:fin] {
			sb.WriteString(padVis(t, cw))
		}
		filas = append(filas, sb.String())
	}
	resumen := fmt.Sprintf("%d IPs · %d sesiones · %d PROD · [N] = varias sesiones", len(grupos), len(servers), prod)
	pad := max((ancho-len([]rune(resumen)))/2, 0)
	filas = append(filas, "", strings.Repeat(" ", pad)+cDim+resumen+cR)
	header := strings.Join(filas, "\n")
	args := []string{"--ansi", "--delimiter=\t", "--with-nth=2", "--query=" + query, "--select-1", "--cycle", "--ellipsis= ", "--multi",
		"--layout=reverse", "--height=90%", "--margin=1,2",
		"--border=rounded", "--border-label= ░▒▓█  PANEL DE CONTROL · SSH (Go)  █▓▒░ ", "--border-label-pos=3",
		"--header=" + header, "--header-border=line", "--input-border=rounded", "--input-label= BUSCAR ",
		"--prompt=  ⟩ ", "--pointer=▶", "--marker=◆", "--info=inline-right", "--no-separator", "--gutter= ", "--scrollbar=┃",
		"--preview=" + self + " preview {1}", "--preview-window=right,42%,border-rounded", "--preview-label= TELEMETRÍA ",
		// estado de todos los servidores en paralelo, una vez abierto el panel
		"--bind=start:reload(" + self + " list --probe)",
		"--bind=ctrl-r:reload(" + self + " list --probe)",
		"--bind=ctrl-n:execute(" + self + " add; read -rsn1 -p '  Enter para volver ')+reload(" + self + " list --probe)",
		"--bind=ctrl-k:execute(a=$(" + self + " pick {1}); [ -n \"$a\" ] && " + self + " copy-id \"$a\"; read -rsn1 -p '  Enter para volver ')",
		"--bind=ctrl-x:execute(read -r -p '  comando ⟩ ' c; " + self + " run \"$c\" {+1}; read -rsn1 -p '  Enter para volver ')",
		"--bind=ctrl-f:execute(a=$(" + self + " pick {1}); [ -n \"$a\" ] && sftp \"$a\")",
		"--bind=ctrl-l:execute(a=$(" + self + " pick {1}); [ -n \"$a\" ] && " + self + " info \"$a\" | less -R; true)",
		"--bind=ctrl-d:execute(a=$(" + self + " pick {1}); [ -n \"$a\" ] && " + self + " rm \"$a\"; read -rsn1 -p '  Enter para volver ')+reload(" + self + " list --probe)",
		"--bind=ctrl-y:execute-silent(" + self + " ip {1} | tr -d '\\n' | /mnt/c/Windows/System32/clip.exe)",
		"--color=bg:-1,fg:#d7cbe8,hl:#8dff3a,fg+:#ffffff,bg+:#2a1a3d,hl+:#b6ff7a:bold",
		"--color=border:#4a2d6e,label:#8dff3a:bold,separator:#4a2d6e,scrollbar:#a35cff",
		"--color=preview-border:#4a2d6e,preview-label:#3ee8c4:bold,input-border:#8dff3a,input-label:#8dff3a:bold",
		"--color=header:#a35cff,header-border:#4a2d6e,prompt:#8dff3a,pointer:#8dff3a,marker:#ffb000,info:#5a4875,spinner:#3ee8c4,query:#ffffff:bold",
	}
	cmd := exec.Command("fzf", args...)
	cmd.Env = append(os.Environ(), "SHELL=/bin/bash")
	cmd.Stdin = pipeList()
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return
	}
	alias := strings.SplitN(strings.TrimSpace(string(out)), "\t", 2)[0]
	if alias != "" {
		if alias = Pick(alias); alias == "" {
			return
		}
		conectar(alias)
	}
}

func pipeList() *os.File {
	r, w, _ := os.Pipe()
	go func() {
		old := os.Stdout
		defer w.Close()
		os.Stdout = w
		listFilas(false)
		os.Stdout = old
	}()
	return r
}

func main() {
	args := os.Args[1:]
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "hosts":
		for _, s := range LoadServers() {
			fmt.Println(s.Alias)
		}
	case "list":
		listFilas(len(args) > 1 && args[1] == "--probe")
	case "preview":
		if len(args) > 1 {
			preview(args[1])
		}
	case "ip":
		if len(args) > 1 {
			if s, ok := Find(LoadServers(), args[1]); ok {
				fmt.Println(s.Host)
			}
		}
	case "add", "-a", "--add":
		if Add(args[1:]) != nil {
			os.Exit(1)
		}
	case "copy-id", "-k":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "uso: s-panel copy-id <alias>")
			os.Exit(1)
		}
		if CopyID(args[1]) != nil {
			os.Exit(1)
		}
	case "check":
		Check()
	case "run":
		if err := Run(args[1:]); err != nil {
			bad(err.Error())
			os.Exit(1)
		}
	case "rm":
		if len(args) < 2 || Remove(args[1]) != nil {
			os.Exit(1)
		}
	case "info":
		if len(args) < 2 || InfoCmd(args[1]) != nil {
			os.Exit(1)
		}
	case "pick":
		if len(args) > 1 {
			fmt.Println(Pick(args[1]))
		}
	case "connect":
		if len(args) > 1 {
			conectar(args[1])
		}
	case "-h", "--help", "help":
		fmt.Println("uso: s-go [filtro] | check | info <h> | run [-e ENV] \"cmd\" [h...] | add | rm <h> | copy-id <h> | connect <h> | hosts | list [--probe] | preview <h> | ip <h>")
	default:
		panel(cmd) // sin argumentos o con filtro: abre el panel
	}
}

func trunc(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// anchoLista estima el ancho (en columnas) del panel izquierdo.
func anchoLista() int {
	cols := 120
	if out, err := exec.Command("sh", "-c", "stty size </dev/tty 2>/dev/null").Output(); err == nil {
		var f, c int
		if n, _ := fmt.Sscanf(string(out), "%d %d", &f, &c); n == 2 && c > 40 {
			cols = c
		}
	}
	w := (cols-6)*58/100 - 4
	return max(w, 45)
}

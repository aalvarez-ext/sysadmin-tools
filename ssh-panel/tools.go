package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func banner(titulo string) {
	fmt.Printf("\n  %s%s░▒▓ %s ▓▒░%s\n\n", cB, cVer, titulo, cR)
}

// Check: diagnóstico de todos los servidores (puerto, latencia, clave).
func Check() {
	servers := LoadServers()
	banner("DIAGNÓSTICO DE RED · SSH")
	type res struct {
		e   Estado
		key bool
	}
	out := make([]res, len(servers))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, s := range servers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out[i].e = Probe(s, 2*time.Second)
			if out[i].e.Up {
				out[i].key = entraSinClave(s.Alias)
			}
		}()
	}
	wg.Wait()

	fmt.Printf("  %s%-5s %-13s %-30s %-11s %s%s\n", cDim, "ENT", "ALIAS", "DESTINO", "LATENCIA", "ACCESO", cR)
	fmt.Printf("  %s%s%s\n", cDim, strings.Repeat("─", 78), cR)
	up, sinClave, caidos := 0, 0, 0
	for i, s := range servers {
		env := s.Entorno()
		estado := cRoj + "○ sin respuesta" + cR
		acceso := cDim + "—" + cR
		lat := fmt.Sprintf("%s%-11s%s", cDim, "—", cR)
		if r := out[i]; r.e.Up {
			up++
			lat = fmt.Sprintf("%s%-11s%s", cVer, fmt.Sprintf("● %d ms", r.e.MS), cR)
			if r.key {
				acceso = cVer + "● sin contraseña" + cR
			} else {
				acceso = cNar + "○ pide contraseña  → s-go copy-id " + s.Alias + cR
				sinClave++
			}
			estado = ""
		} else {
			caidos++
		}
		if estado != "" {
			lat = estado
			fmt.Printf("  %s%-5s%s %s%-13s%s %s%-30s%s %s\n", colorEntorno(env), env, cR, cB+cTxt, s.Alias, cR, cMorC, destino(s), cR, lat)
			continue
		}
		fmt.Printf("  %s%-5s%s %s%-13s%s %s%-30s%s %s %s\n", colorEntorno(env), env, cR, cB+cTxt, s.Alias, cR, cMorC, destino(s), cR, lat, acceso)
	}
	fmt.Printf("  %s%s%s\n", cDim, strings.Repeat("─", 78), cR)
	fmt.Printf("  %s%d en línea%s  ·  %s%d sin respuesta%s  ·  %s%d piden contraseña%s  ·  %d total\n\n",
		cVer, up, cR, cRoj, caidos, cR, cNar, sinClave, cR, len(servers))
}

// Run: ejecuta un comando en varios servidores en paralelo.
//
//	s-go run [-e PROD|TEST|DESA] "comando" [host ...]
func Run(args []string) error {
	env := ""
	if len(args) >= 2 && args[0] == "-e" {
		env = strings.ToUpper(args[1])
		args = args[2:]
	}
	if len(args) == 0 {
		return fmt.Errorf(`uso: s-go run [-e PROD|TEST|DESA] "comando" [host ...]`)
	}
	cmd, names := args[0], args[1:]
	all := LoadServers()
	var targets []Server
	if len(names) == 0 && env == "" {
		return fmt.Errorf("indica hosts o -e ENTORNO")
	}
	for _, n := range names {
		s, ok := Find(all, n)
		if !ok {
			return fmt.Errorf("host desconocido: %s", n)
		}
		targets = append(targets, s)
	}
	if env != "" {
		for _, s := range all {
			if s.Entorno() == env {
				targets = append(targets, s)
			}
		}
	}
	prod := 0
	for _, t := range targets {
		if t.Entorno() == "PROD" {
			prod++
		}
	}
	banner("EJECUCIÓN MULTI-SERVIDOR")
	fmt.Printf("  %sComando%s  %s%s%s\n  %sObjetivos%s %s%d servidores%s\n", cDim, cR, cB+cTxt, cmd, cR, cDim, cR, cMorC, len(targets), cR)
	if prod > 0 {
		fmt.Printf("\n  %s%s▲ %d servidor(es) de PRODUCCIÓN ▲%s\n", cRoj, cB, prod, cR)
		fmt.Printf("  %sEscribe PROD para continuar:%s ", cNar, cR)
		r, _ := stdin.ReadString('\n')
		if strings.TrimSpace(r) != "PROD" {
			return fmt.Errorf("cancelado")
		}
	}
	type res struct {
		out []byte
		err error
		dur time.Duration
	}
	rs := make([]res, len(targets))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			t0 := time.Now()
			c := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "-o", "LogLevel=ERROR", t.Alias, cmd)
			var b bytes.Buffer
			c.Stdout, c.Stderr = &b, &b
			err := c.Run()
			rs[i] = res{b.Bytes(), err, time.Since(t0)}
		}()
	}
	wg.Wait()
	fallos := 0
	for i, t := range targets {
		estado := cVer + "● ok" + cR
		if rs[i].err != nil {
			estado = cRoj + "× " + rs[i].err.Error() + cR
			fallos++
		}
		fmt.Printf("\n  %s▍%s%s %s%s%s  %s%s%s  %s%dms%s\n", colorEntorno(t.Entorno()), cR, cB, cTxt, t.Alias, cR, cMorC, destino(t), cR, cDim, rs[i].dur.Milliseconds(), cR)
		fmt.Printf("  %s▍%s %s\n", colorEntorno(t.Entorno()), cR, estado)
		for _, l := range strings.Split(strings.TrimRight(string(rs[i].out), "\n"), "\n") {
			if l != "" {
				fmt.Printf("  %s│%s %s\n", cDim, cR, l)
			}
		}
	}
	fmt.Printf("\n  %s%d ok%s  ·  %s%d con error%s\n\n", cVer, len(targets)-fallos, cR, cRoj, fallos, cR)
	return nil
}

// Remove quita un servidor de ~/.ssh/config (con respaldo y confirmación).
func Remove(alias string) error {
	s, found := Find(LoadServers(), alias)
	if !found {
		return fmt.Errorf("'%s' no existe", alias)
	}
	banner("ELIMINAR SERVIDOR")
	fmt.Printf("  %s%s%s  %s%s%s\n\n", cB+cTxt, s.Alias, cR, cMorC, destino(s), cR)
	if !si(preguntar(cRoj+"¿Quitar de ~/.ssh/config? (s/n)"+cR, "n")) {
		return fmt.Errorf("cancelado")
	}
	for _, f := range configFiles() {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		lines := strings.Split(string(b), "\n")
		var out []string
		changed := false
		for i := 0; i < len(lines); i++ {
			k, v := splitDirective(lines[i])
			if k != "host" || !contiene(v, alias) {
				out = append(out, lines[i])
				continue
			}
			changed = true
			if len(v) > 1 { // otros nombres comparten el bloque: solo quitar este
				var resto []string
				for _, n := range v {
					if n != alias {
						resto = append(resto, n)
					}
				}
				out = append(out, "Host "+strings.Join(resto, " "))
				continue
			}
			// quitar el bloque completo (y el comentario "agregado con…" previo)
			if n := len(out); n > 0 && strings.HasPrefix(out[n-1], "# agregado con s-panel") {
				out = out[:n-1]
				if n > 1 && out[n-2] == "" {
					out = out[:n-2]
				}
			}
			for i+1 < len(lines) {
				k2, _ := splitDirective(lines[i+1])
				if k2 == "host" || k2 == "match" || strings.HasPrefix(strings.TrimSpace(lines[i+1]), "#") {
					break
				}
				i++
			}
		}
		if changed {
			os.WriteFile(f+".bak-s-panel", b, 0o600)
			if err := os.WriteFile(f, []byte(strings.Join(out, "\n")), 0o600); err != nil {
				return err
			}
			base := filepath.Base(f)
			ok("eliminado de " + base + " (respaldo: " + base + ".bak-s-panel)")
			return nil
		}
	}
	return fmt.Errorf("no encontré el bloque en la configuración")
}

func contiene(l []string, x string) bool {
	for _, v := range l {
		if v == x {
			return true
		}
	}
	return false
}

// Info imprime la ficha remota completa (sin caché).
func InfoCmd(alias string) error {
	s, ok := Find(LoadServers(), alias)
	if !ok {
		return fmt.Errorf("'%s' no existe", alias)
	}
	banner("TELEMETRÍA · " + strings.ToUpper(s.Alias))
	i, okk := FetchInfo(alias, true)
	if !okk {
		return fmt.Errorf("no pude consultar %s (¿requiere contraseña? usa: s-go copy-id %s)", alias, alias)
	}
	RenderInfo(i, func(k, v string) { fmt.Printf("  %s%-10s%s %s\n", cDim, k, cR, v) })
	fmt.Println()
	return nil
}

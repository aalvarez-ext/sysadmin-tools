package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var reNombre = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
var reHost = regexp.MustCompile(`^[A-Za-z0-9._:-]+$`)
var rePuerto = regexp.MustCompile(`^[0-9]+$`)

var stdin = bufio.NewReader(os.Stdin)

func preguntar(texto, def string) string {
	d := ""
	if def != "" {
		d = " " + cDim + "[" + def + "]" + cR
	}
	fmt.Printf("  %s%s%s%s %s⟩%s ", cMorC, texto, cR, d, cVer, cR)
	r, _ := stdin.ReadString('\n')
	r = strings.TrimSpace(r)
	if r == "" {
		return def
	}
	return r
}

func ok(m string)  { fmt.Printf("  %s●%s %s\n", cVer, cR, m) }
func bad(m string) { fmt.Fprintf(os.Stderr, "  %s× %s%s\n", cRoj, m, cR) }

func clavePath() string { return filepath.Join(sshDir(), "id_ed25519") }

func asegurarClave() error {
	if _, err := os.Stat(clavePath()); err == nil {
		return nil
	}
	os.MkdirAll(sshDir(), 0o700)
	fmt.Printf("  %sNo hay clave SSH; creando %s (ed25519)…%s\n", cNar, clavePath(), cR)
	host, _ := os.Hostname()
	return run("ssh-keygen", "-t", "ed25519", "-f", clavePath(), "-C", currentUser()+"@"+host)
}

func run(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

func entraSinClave(alias string) bool {
	return exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", alias, "true").Run() == nil
}

// CopyID instala la clave pública y verifica el acceso sin contraseña.
func CopyID(alias string) error {
	if err := asegurarClave(); err != nil {
		return err
	}
	if entraSinClave(alias) {
		ok(alias + " ya entra sin contraseña")
		return nil
	}
	fmt.Printf("  %sInstalando clave pública en %s (te pedirá la contraseña una vez)…%s\n\n", cCia, alias, cR)
	if err := run("ssh-copy-id", "-i", clavePath()+".pub", alias); err != nil {
		bad("ssh-copy-id falló")
		return err
	}
	fmt.Println()
	if !entraSinClave(alias) {
		bad("la clave se copió pero el login sin contraseña no funcionó (revisa permisos de ~/.ssh en el servidor)")
		return fmt.Errorf("verificación fallida")
	}
	ok("acceso sin contraseña verificado en " + alias)
	return nil
}

func escribirConfig(s Server) error {
	cfg := filepath.Join(sshDir(), "config")
	os.MkdirAll(sshDir(), 0o700)
	if prev, err := os.ReadFile(cfg); err == nil {
		os.WriteFile(cfg+".bak-s-panel", prev, 0o600)
	}
	f, err := os.OpenFile(cfg, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	names := strings.Join(append([]string{s.Alias}, s.Otros...), " ")
	var b strings.Builder
	fmt.Fprintf(&b, "\n# agregado con s-panel el %s\nHost %s\n    HostName %s\n    User %s\n", time.Now().Format("2006-01-02"), names, s.Host, s.User)
	if s.Port != "22" {
		fmt.Fprintf(&b, "    Port %s\n", s.Port)
	}
	if _, err := f.WriteString(b.String()); err != nil {
		return err
	}
	ok("agregado a ~/.ssh/config (respaldo: config.bak-s-panel)")
	return nil
}

func si(r string) bool {
	return strings.HasPrefix(strings.ToLower(r), "s") || strings.HasPrefix(strings.ToLower(r), "y")
}

// Add: s-panel add [alias] [usuario@host[:puerto]]
func Add(args []string) error {
	fmt.Printf("\n  %s%s░▒▓ NUEVO SERVIDOR ▓▒░%s\n\n", cB, cVer, cR)
	var alias, dest string
	if len(args) > 0 {
		alias = args[0]
	}
	if len(args) > 1 {
		dest = args[1]
	}
	if alias == "" {
		alias = preguntar("Alias corto (ej: bprod3)", "")
	}
	if !reNombre.MatchString(alias) {
		bad("alias inválido (usa letras, números, . _ -)")
		return fmt.Errorf("alias inválido")
	}
	if _, existe := Find(LoadServers(), alias); existe {
		bad("'" + alias + "' ya existe en ~/.ssh/config")
		return fmt.Errorf("duplicado")
	}

	s := Server{Alias: alias, User: currentUser(), Port: "22"}
	if dest != "" {
		if i := strings.Index(dest, "@"); i >= 0 {
			s.User, dest = dest[:i], dest[i+1:]
		}
		if i := strings.LastIndex(dest, ":"); i >= 0 && !strings.Contains(dest[i+1:], ":") {
			s.Port, dest = dest[i+1:], dest[:i]
		}
		s.Host = dest
	} else {
		s.Host = preguntar("IP o nombre del servidor", "")
		s.User = preguntar("Usuario", s.User)
		s.Port = preguntar("Puerto", "22")
	}
	s.Otros = strings.Fields(preguntar("Otros nombres (opcional, separados por espacio)", ""))

	if s.Host == "" || !reHost.MatchString(s.Host) || !reNombre.MatchString(s.User) || !rePuerto.MatchString(s.Port) {
		bad("datos inválidos o incompletos")
		return fmt.Errorf("datos inválidos")
	}
	for _, n := range s.Otros {
		if !reNombre.MatchString(n) {
			bad("nombre inválido: " + n)
			return fmt.Errorf("nombre inválido")
		}
		if _, existe := Find(LoadServers(), n); existe {
			bad("'" + n + "' ya existe en ~/.ssh/config")
			return fmt.Errorf("duplicado")
		}
	}

	fmt.Printf("\n  %sAlias%s %s%s%s %s%s%s\n  %sDestino%s %s%s@%s:%s%s\n\n", cDim, cR, cB+cVer, s.Alias, cR, cDim, strings.Join(s.Otros, " "), cR,
		cDim, cR, cMorC, s.User, s.Host, s.Port, cR)
	if !si(preguntar("¿Agregar y configurar acceso sin contraseña? (s/n)", "s")) {
		fmt.Println("  cancelado")
		return fmt.Errorf("cancelado")
	}

	if !Probe(s, 4*time.Second).Up {
		bad("no responde " + s.Host + ":" + s.Port)
		if !si(preguntar("¿Agregar de todos modos sin copiar la clave? (s/n)", "n")) {
			return fmt.Errorf("sin respuesta")
		}
		return escribirConfig(s)
	}
	if err := escribirConfig(s); err != nil {
		return err
	}
	if err := CopyID(s.Alias); err != nil {
		fmt.Printf("  %sEl host quedó en la config; reintenta con: s-panel copy-id %s%s\n", cNar, s.Alias, cR)
		return err
	}
	return nil
}

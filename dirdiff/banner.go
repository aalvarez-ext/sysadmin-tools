package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Colores del tema (verdes/púrpuras/cian de la interfaz) en truecolor ANSI.
type palette struct{ on bool }

func newPalette() palette {
	if os.Getenv("NO_COLOR") != "" {
		return palette{}
	}
	st, err := os.Stdout.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return palette{} // salida redirigida: sin colores
	}
	return palette{on: true}
}

func (p palette) c(rgb, s string) string {
	if !p.on {
		return s
	}
	return "\x1b[38;2;" + rgb + "m" + s + "\x1b[0m"
}
func (p palette) bold(s string) string {
	if !p.on {
		return s
	}
	return "\x1b[1m" + s + "\x1b[0m"
}
func (p palette) neon(s string) string   { return p.c("141;255;58", s) }
func (p palette) purple(s string) string { return p.c("163;92;255", s) }
func (p palette) cyan(s string) string   { return p.c("62;232;196", s) }
func (p palette) amber(s string) string  { return p.c("255;176;0", s) }
func (p palette) red(s string) string    { return p.c("255;79;109", s) }
func (p palette) dim(s string) string    { return p.c("143;124;174", s) }

type bannerInfo struct {
	url, listen string
	public      bool
	edit        bool
	sudo        bool
	a, b        string
	excludes    []string
}

// printBanner muestra al arrancar cómo está configurado el programa y por qué.
func printBanner(i bannerInfo) {
	p := newPalette()
	row := func(label, value string) { fmt.Printf("  %s  %s\n", p.cyan(fmt.Sprintf("%-9s", label)), value) }
	cont := func(s string) { fmt.Printf("  %s  %s\n", strings.Repeat(" ", 9), s) }

	fmt.Println()
	fmt.Println(p.neon(p.bold("  ⇄ DIRDIFF")) + p.dim("  comparador de directorios y archivos"))
	fmt.Println(p.purple("  ───────────────────────────────────────────────────────────────"))
	row("Interfaz", p.bold(i.url))

	// --- acceso
	if i.public {
		where := i.listen
		for _, pre := range []string{"[::]:", "0.0.0.0:"} {
			if strings.HasPrefix(where, pre) {
				where = "todas las interfaces, puerto " + strings.TrimPrefix(where, pre)
			}
		}
		row("Acceso", p.amber("RED")+" · escucha en "+where+"; accesible desde otros equipos por la IP de la URL")
		cont(p.dim("Quien tenga la URL completa (incluye el token) puede leer los archivos que tu usuario puede leer,"))
		cont(p.dim("y los servidores a los que tus llaves SSH den acceso. Va por HTTP sin cifrar."))
		cont(p.dim("Para restringirlo a esta máquina: ") + p.neon("-local"))
	} else {
		row("Acceso", p.neon("LOCAL")+" · solo esta máquina (127.0.0.1); nadie más en la red puede conectarse")
	}

	// --- edición
	if i.edit {
		row("Edición", p.amber("ACTIVA")+" · se pueden aplicar bloques, copiar y editar archivos locales")
		cont(p.dim("Antes de escribir se guarda un respaldo en ~/.dirdiff/backups y el aviso ofrece Deshacer."))
		cont(p.dim("Solo escribe dentro de las dos carpetas comparadas; no está disponible con rutas remotas (SSH)."))
		if i.public {
			cont(p.red("⚠ Edición + acceso por red: cualquiera con la URL podría modificar tus archivos. Considera -local."))
		}
	} else {
		row("Edición", p.neon("SOLO LECTURA")+" · no se modifica ningún archivo")
		cont(p.dim("La escritura está desactivada por defecto porque el programa puede escuchar en la red y una"))
		cont(p.dim("comparación no debería poder alterar archivos sin que lo decidas. Para habilitarla: ") + p.neon("-edit"))
	}

	// --- ssh
	if _, err := exec.LookPath("ssh"); err != nil {
		row("SSH", p.red("NO DISPONIBLE")+" · no encuentro el comando ssh en esta máquina")
	} else {
		row("SSH", "rutas remotas con "+p.bold("usuario@host:/ruta")+" (local↔remoto o remoto↔remoto)")
		cont(p.dim("Usa tu ssh: respeta ~/.ssh/config, llaves y ssh-agent. No puede pedir contraseña de login,"))
		cont(p.dim("y la huella del servidor debe estar aceptada (haz una vez: ssh host). El servidor necesita"))
		cont(p.dim("find y sha256sum de GNU. Los archivos sin permiso de lectura salen como error."))
	}
	if i.sudo {
		row("Sudo", p.amber("ACTIVADO")+" · los servidores se leen con sudo (archivos root:root)")
		cont(p.dim("La contraseña se pide AQUÍ, en esta terminal, una vez por servidor; nunca en el navegador."))
	} else {
		row("Sudo", "desactivado · para leer archivos root:root en servidores usa "+p.neon("-sudo"))
	}

	// --- datos de la comparación
	if i.a != "" && i.b != "" {
		row("Compara", i.a+p.purple("  ⟷  ")+i.b)
	} else {
		row("Compara", "elige las rutas A y B desde la interfaz")
	}
	if len(i.excludes) > 0 {
		row("Excluye", strings.Join(i.excludes, ", "))
	}

	fmt.Println(p.purple("  ───────────────────────────────────────────────────────────────"))
	fmt.Println(p.dim("  Opciones: ") + "-local  -edit  -sudo  -x PATRÓN  -port N  -listen IP  -no-open  -text" + p.dim("   (-h: ayuda)"))
	fmt.Println(p.dim("  En la interfaz, el icono ? de cada sección explica cómo usarla."))
	fmt.Println(p.dim("  Ctrl+C para salir."))
	fmt.Println()
}

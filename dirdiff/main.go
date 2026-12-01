// dirdiff compara archivos o directorios, con interfaz web local lado a lado
// (un solo ejecutable, sin dependencias) o en modo texto.
//
// Uso:
//
//	dirdiff                       abre la interfaz y eliges las rutas ahí
//	dirdiff <A> <B>               abre la interfaz ya comparando A y B
//	dirdiff -text [-d] <A> <B>    salida en terminal
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	var excludes multiFlag
	flag.Var(&excludes, "x", "patrón glob a excluir (nombre o ruta relativa); repetible")
	text := flag.Bool("text", false, "modo texto en terminal (sin interfaz web)")
	showSame := flag.Bool("s", false, "(modo texto) mostrar también los idénticos")
	showDiff := flag.Bool("d", false, "(modo texto) mostrar diff línea a línea")
	port := flag.Int("port", 0, "puerto de la interfaz (0 = automático)")
	listen := flag.String("listen", "0.0.0.0", "dirección en la que escucha (0.0.0.0 = todas las interfaces, accesible por la IP de la máquina)")
	local := flag.Bool("local", false, "escuchar solo en 127.0.0.1 (no accesible desde la red)")
	sudo := flag.Bool("sudo", false, "en rutas remotas (SSH) leer con sudo, para archivos root:root; pide la contraseña en esta terminal")
	edit := flag.Bool("edit", false, "permitir editar/copiar/aplicar cambios a archivos desde la interfaz (con respaldo y deshacer)")
	noOpen := flag.Bool("no-open", false, "no abrir el navegador automáticamente")
	flag.Usage = func() {
		n := filepath.Base(os.Args[0])
		fmt.Fprintf(os.Stderr, "Uso: %s [opciones] [<A> <B>]\n\n", n)
		fmt.Fprintf(os.Stderr, "A y B: carpetas o archivos, locales o de un servidor por SSH (usuario@host:/ruta).\n\nEjemplos:\n")
		fmt.Fprintf(os.Stderr, "  %s                                   abre la interfaz y eliges las rutas ahí\n", n)
		fmt.Fprintf(os.Stderr, "  %s -local /etc/httpd ~/copia         solo accesible desde esta máquina\n", n)
		fmt.Fprintf(os.Stderr, "  %s srv1:/etc/httpd srv2:/etc/httpd   compara dos servidores por SSH\n", n)
		fmt.Fprintf(os.Stderr, "  %s -sudo srv1:/etc/httpd ~/copia     lee como root en el servidor (pide la contraseña aquí)\n", n)
		fmt.Fprintf(os.Stderr, "  %s -edit -local A B                  permite aplicar cambios y editar archivos locales\n", n)
		fmt.Fprintf(os.Stderr, "  %s -text -d A B                      salida en la terminal con diff línea a línea\n\n", n)
		fmt.Fprintf(os.Stderr, "Por defecto escucha en la red (accesible por la IP de la máquina) y en solo lectura.\nLas opciones van ANTES de las rutas.\n\nOpciones:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	useSudo = *sudo
	if flag.NArg() != 0 && flag.NArg() != 2 {
		flag.Usage()
		os.Exit(2)
	}
	if *text {
		if flag.NArg() != 2 {
			flag.Usage()
			os.Exit(2)
		}
		os.Exit(runText(flag.Arg(0), flag.Arg(1), excludes, *showSame, *showDiff))
	}

	var a, b string
	if flag.NArg() == 2 {
		a, b = absPath(flag.Arg(0)), absPath(flag.Arg(1))
	}
	if *local {
		*listen = "127.0.0.1"
	}
	if err := serve(*listen, *port, !*noOpen, *edit, a, b, excludes); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
}

func absPath(p string) string {
	if isRemoteSpec(p) {
		return p
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// runText imprime el resultado en terminal. Devuelve el código de salida
// (como diff(1): 0 = iguales, 1 = diferencias, 2 = error).
func runText(a, b string, excludes []string, showSame, showDiff bool) int {
	res, err := Compare(a, b, excludes)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 2
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(os.Stderr, "aviso:", w)
	}
	for _, it := range res.Items {
		rel := it.Path
		if res.FileMode {
			rel = ""
		}
		switch it.Status {
		case "onlyA":
			fmt.Printf("< solo en A: %s\n", it.Path)
		case "onlyB":
			fmt.Printf("> solo en B: %s\n", it.Path)
		case "same":
			if showSame {
				fmt.Printf("= igual:     %s\n", it.Path)
			}
		case "error":
			fmt.Printf("! error en %s: %s\n", it.Path, it.Note)
		default:
			fmt.Printf("~ distinto:  %s (%s)\n", it.Path, it.Note)
			if showDiff {
				da, _ := ParseSide(a).Read(rel, maxDiffBytes)
				db, _ := ParseSide(b).Read(rel, maxDiffBytes)
				fmt.Print(textDiff(da, db, "    "))
			}
		}
	}
	c := res.Counts
	fmt.Printf("\nResumen: %d solo en A, %d solo en B, %d distintos, %d iguales", c["onlyA"], c["onlyB"], c["diff"], c["same"])
	if c["error"] > 0 {
		fmt.Printf(", %d con error", c["error"])
	}
	fmt.Println()
	if c["onlyA"]+c["onlyB"]+c["diff"]+c["error"] > 0 {
		return 1
	}
	return 0
}

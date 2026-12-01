package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Modo -sudo: los comandos de lectura en servidores remotos se ejecutan con sudo, para poder
// leer archivos root:root (certificados, configuraciones 640). La contraseña se pide UNA vez
// por servidor en la terminal donde corre dirdiff (nunca en el navegador), se guarda solo en
// memoria y viaja por el canal SSH cifrado hacia `sudo -S`.

var useSudo bool

type sudoState struct {
	nopass bool   // sudo -n funciona (NOPASSWD)
	pw     string // contraseña en memoria
	ready  bool
}

var sudoCache = struct {
	sync.Mutex
	m map[string]*sudoState
}{m: map[string]*sudoState{}}

// promptPassword pide la contraseña en la terminal sin mostrarla. Se puede reemplazar en tests.
var promptPassword = func(target string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("no hay terminal para pedir la contraseña de sudo de %s (¿está dirdiff en segundo plano?)", target)
	}
	defer tty.Close()
	fmt.Fprintf(tty, "\n[dirdiff] Contraseña de sudo para %s: ", target)
	off := exec.Command("stty", "-echo")
	off.Stdin = tty
	off.Run()
	defer func() {
		on := exec.Command("stty", "echo")
		on.Stdin = tty
		on.Run()
		fmt.Fprintln(tty)
	}()
	line, err := bufio.NewReader(tty).ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// sudoFor devuelve cómo ejecutar sudo en el servidor: password vacía = sudo -n.
func (r *remoteSide) sudoFor() (*sudoState, error) {
	sudoCache.Lock()
	st := sudoCache.m[r.target]
	if st == nil {
		st = &sudoState{}
		sudoCache.m[r.target] = st
	}
	sudoCache.Unlock()

	sudoCache.Lock() // serializa para no pedir dos veces la contraseña
	defer sudoCache.Unlock()
	if st.ready {
		return st, nil
	}
	// ¿sudo sin contraseña?
	_, _, code, err := r.runRaw(`sudo -n true`, nil, 20*time.Second)
	if err != nil {
		return nil, err
	}
	if code == 0 {
		st.nopass, st.ready = true, true
		return st, nil
	}
	for attempt := 0; attempt < 3; attempt++ {
		pw, err := promptPassword(r.target)
		if err != nil {
			return nil, err
		}
		_, _, code, err := r.runRaw(`sudo -S -p '' true`, strings.NewReader(pw+"\n"), 20*time.Second)
		if err != nil {
			return nil, err
		}
		if code == 0 {
			st.pw, st.ready = pw, true
			return st, nil
		}
		fmt.Fprintf(os.Stderr, "[dirdiff] Contraseña de sudo incorrecta para %s\n", r.target)
	}
	return nil, fmt.Errorf("sudo en %s: contraseña incorrecta o usuario sin permisos de sudo", r.target)
}

// wrapSudo envuelve un script y su stdin para ejecutarlo con sudo. HOME se evalúa antes
// de sudo para que "~" siga siendo el home del usuario SSH.
func wrapSudo(script string, stdin io.Reader, st *sudoState) (string, io.Reader) {
	if st.nopass {
		return `sudo -n env HOME="$HOME" sh -c ` + shq(script), stdin
	}
	pre := strings.NewReader(st.pw + "\n")
	if stdin == nil {
		return `sudo -S -p '' env HOME="$HOME" sh -c ` + shq(script), pre
	}
	return `sudo -S -p '' env HOME="$HOME" sh -c ` + shq(script), io.MultiReader(pre, stdin)
}

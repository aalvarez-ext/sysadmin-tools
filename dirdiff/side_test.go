package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Simula ssh y sudo con scripts locales para probar la tubería sin servidores reales:
// "ssh" ejecuta el script con sh; "sudo" valida la contraseña recibida por stdin.
func setupShims(t *testing.T, sudoPass string) {
	t.Helper()
	dir := t.TempDir()
	ssh := `#!/bin/sh
# salta opciones -o X hasta "--", luego destino y script
while [ "$1" != "--" ]; do shift; done; shift; shift
exec sh -c "$1"
`
	sudo := `#!/bin/sh
if [ "$1" = "-n" ]; then
  [ -n "$SHIM_NOPASS" ] || { echo "sudo: a password is required" >&2; exit 1; }
  shift
elif [ "$1" = "-S" ]; then
  shift; shift; shift   # -S -p ''
  IFS= read -r pw
  [ "$pw" = "` + sudoPass + `" ] || { echo "sudo: incorrect password" >&2; exit 1; }
fi
exec "$@"
`
	os.WriteFile(filepath.Join(dir, "ssh"), []byte(ssh), 0o755)
	os.WriteFile(filepath.Join(dir, "sudo"), []byte(sudo), 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func mk(t *testing.T, files map[string]string) string {
	d := t.TempDir()
	for p, c := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(d, p)), 0o755)
		os.WriteFile(filepath.Join(d, p), []byte(c), 0o644)
	}
	return d
}

func TestRemoteCompare(t *testing.T) {
	setupShims(t, "secreto")
	useSudo = false
	local := mk(t, map[string]string{"a.txt": "igual", "b.txt": "uno", "sub/c.txt": "x", "solo.txt": "s", "x.log": "ruido"})
	remote := mk(t, map[string]string{"a.txt": "igual", "b.txt": "dos", "sub/c.txt": "x", "otro.txt": "o", "x.log": "ruido2"})
	res, err := Compare(local, "srv1:"+remote, []string{"*.log"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, it := range res.Items {
		got[it.Path] = it.Status
	}
	want := map[string]string{"a.txt": "same", "b.txt": "diff", "sub/c.txt": "same", "solo.txt": "onlyA", "otro.txt": "onlyB"}
	if len(got) != len(want) {
		t.Fatalf("items: %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, esperado %q", k, got[k], v)
		}
	}
	if !res.Remote {
		t.Error("Remote debería ser true")
	}
	data, err := ParseSide("srv1:"+remote).Read("b.txt", 1<<20)
	if err != nil || string(data) != "dos" {
		t.Errorf("Read remoto: %q %v", data, err)
	}
	if _, err := ParseSide("srv1:"+remote).Read("nope.txt", 1<<20); !os.IsNotExist(err) {
		t.Errorf("esperaba no existe: %v", err)
	}
}

func TestRemoteSudoPassword(t *testing.T) {
	setupShims(t, "secreto")
	useSudo = true
	defer func() { useSudo = false; sudoCache.m = map[string]*sudoState{} }()
	sudoCache.m = map[string]*sudoState{}
	calls := 0
	promptPassword = func(string) (string, error) { calls++; return "secreto", nil }
	remote := mk(t, map[string]string{"a.txt": "hola", "d/b.txt": "mundo"})
	local := mk(t, map[string]string{"a.txt": "hola", "d/b.txt": "MUNDO"})
	res, err := Compare("usr@srv2:"+remote, local, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Counts["same"] != 1 || res.Counts["diff"] != 1 {
		t.Errorf("conteos: %v", res.Counts)
	}
	if calls != 1 {
		t.Errorf("la contraseña se pidió %d veces (esperado 1)", calls)
	}
}

func TestRemoteSudoWrongAndNopass(t *testing.T) {
	setupShims(t, "secreto")
	useSudo = true
	defer func() { useSudo = false; sudoCache.m = map[string]*sudoState{} }()
	sudoCache.m = map[string]*sudoState{}
	promptPassword = func(string) (string, error) { return "mala", nil }
	d := mk(t, map[string]string{"a": "1"})
	if _, err := Compare("srv3:"+d, d, nil); err == nil || !strings.Contains(err.Error(), "contraseña incorrecta") {
		t.Errorf("esperaba error de contraseña: %v", err)
	}
	sudoCache.m = map[string]*sudoState{}
	t.Setenv("SHIM_NOPASS", "1")
	promptPassword = func(string) (string, error) { t.Error("no debería pedir contraseña con NOPASSWD"); return "", nil }
	if _, err := Compare("srv4:"+d, d, nil); err != nil {
		t.Errorf("con NOPASSWD: %v", err)
	}
}

func TestParseRemote(t *testing.T) {
	cases := map[string]bool{
		"srv:/etc": true, "usr@srv:/etc": true, "usr@srv.dom.cl:": true, "/home/x:y": false,
		`C:\Users`: false, "C:/x": false, "-oProxyCommand=x:/a": false, "./dir:foo": false, "a@-b:/x": false,
	}
	for in, want := range cases {
		if _, _, ok := parseRemote(in); ok != want {
			t.Errorf("parseRemote(%q) = %v, esperado %v", in, ok, want)
		}
	}
}

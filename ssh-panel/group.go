package main

import (
	"os"
	"os/exec"
	"strings"
	"time"
)

// Grupo reúne las sesiones (alias/usuarios) que apuntan a la misma IP.
type Grupo struct {
	Host    string
	Rep     Server   // sesión representante (la más usada recientemente)
	Sesions []Server // todas, la representante primero
}

// Agrupar agrupa por IP/host manteniendo el orden de aparición.
func Agrupar(servers []Server) []Grupo {
	idx := map[string]int{}
	var gs []Grupo
	for _, s := range servers {
		i, ok := idx[s.Host]
		if !ok {
			idx[s.Host] = len(gs)
			gs = append(gs, Grupo{Host: s.Host, Rep: s})
			i = len(gs) - 1
		}
		gs[i].Sesions = append(gs[i].Sesions, s)
	}
	return gs
}

func (g Grupo) Usuarios() []string {
	var u []string
	for _, s := range g.Sesions {
		u = append(u, s.User)
	}
	return u
}

func (g Grupo) Ultimo(h map[string]Uso) time.Time {
	var t time.Time
	for _, s := range g.Sesions {
		if l := h[s.Alias].Last; l.After(t) {
			t = l
		}
	}
	return t
}

// GrupoDe devuelve el grupo que contiene al alias dado.
func GrupoDe(alias string) (Grupo, bool) {
	s, ok := Find(LoadServers(), alias)
	if !ok {
		return Grupo{}, false
	}
	for _, g := range Agrupar(LoadServers()) {
		if g.Host == s.Host {
			return g, true
		}
	}
	return Grupo{}, false
}

// Pick devuelve el alias a usar: si la IP tiene varias sesiones abre un
// selector (fzf) para elegir; si tiene una, la devuelve directamente.
func Pick(alias string) string {
	g, ok := GrupoDe(alias)
	if !ok {
		return ""
	}
	if len(g.Sesions) == 1 {
		return g.Sesions[0].Alias
	}
	hist := LoadHistory()
	env := g.Rep.Entorno()
	c := colorEntorno(env)
	var b strings.Builder
	for _, s := range g.Sesions {
		u := hist[s.Alias]
		otros := strings.Join(s.Otros, " ")
		b.WriteString(s.Alias + "\t" + c + "▍" + cR + " " + cMor + padVis(s.User, 16) + cR + " " + cB + cTxt + padVis(s.Alias, 14) + cR + " " + cDim + padVis(otros, 18) + cR + " " + cCia + Hace(u.Last) + cR + "\n")
	}
	cmd := exec.Command("fzf", "--ansi", "--delimiter=\t", "--with-nth=2", "--cycle", "--layout=reverse",
		"--height=~50%", "--margin=1,2", "--border=rounded",
		"--border-label= ░▒▓  "+g.Host+" · "+itoa(len(g.Sesions))+" SESIONES  ▓▒░ ", "--border-label-pos=3",
		"--header=ENTER elegir sesión  ·  ESC cancelar\n"+c+"■ "+env+cR+"  usuarios disponibles en este servidor",
		"--header-border=line", "--prompt=  ⟩ ", "--pointer=▶", "--info=inline-right", "--no-separator", "--gutter= ",
		"--color=bg:-1,fg:#d7cbe8,hl:#8dff3a,fg+:#ffffff,bg+:#2a1a3d,hl+:#b6ff7a:bold",
		"--color=border:#4a2d6e,label:#8dff3a:bold,header:#a35cff,header-border:#4a2d6e,prompt:#8dff3a,pointer:#8dff3a,info:#5a4875")
	cmd.Stdin = strings.NewReader(b.String())
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.SplitN(strings.TrimSpace(string(out)), "\t", 2)[0]
}

func itoa(n int) string {
	return strings.TrimSpace(strings.Replace(time.Duration(n).String(), "ns", "", 1))
}

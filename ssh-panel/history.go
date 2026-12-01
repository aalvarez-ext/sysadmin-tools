package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Uso registra cuántas veces y cuándo te conectaste a cada servidor.
type Uso struct {
	Count int       `json:"count"`
	Last  time.Time `json:"last"`
}

func statePath() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local/state/s-panel/history.json")
}

func cacheDir() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".cache/s-panel")
}

func LoadHistory() map[string]Uso {
	m := map[string]Uso{}
	if b, err := os.ReadFile(statePath()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func Record(alias string) {
	m := LoadHistory()
	u := m[alias]
	u.Count++
	u.Last = time.Now()
	m[alias] = u
	os.MkdirAll(filepath.Dir(statePath()), 0o700)
	if b, err := json.Marshal(m); err == nil {
		os.WriteFile(statePath(), b, 0o600)
	}
}

// SortByRecent deja primero los servidores usados hace poco; el resto conserva
// el orden del archivo de configuración.
func SortByRecent(servers []Server, h map[string]Uso) {
	sort.SliceStable(servers, func(i, j int) bool {
		a, b := h[servers[i].Alias].Last, h[servers[j].Alias].Last
		return a.After(b)
	})
}

func Hace(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "ahora"
	case d < time.Hour:
		return fmt.Sprintf("hace %d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("hace %d h", int(d.Hours()))
	}
	return fmt.Sprintf("hace %d días", int(d.Hours()/24))
}

// HaceCorto es la versión compacta para la lista: ahora, 9m, 3h, 2d.
func HaceCorto(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "ahora"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Estado de un servidor tras sondear su puerto SSH.
type Estado struct {
	Up bool
	MS int64
}

func Probe(s Server, timeout time.Duration) Estado {
	t0 := time.Now()
	c, err := net.DialTimeout("tcp", net.JoinHostPort(s.Host, s.Port), timeout)
	if err != nil {
		return Estado{}
	}
	c.Close()
	return Estado{Up: true, MS: time.Since(t0).Milliseconds()}
}

// ProbeAll sondea todos los servidores en paralelo.
func ProbeAll(servers []Server, timeout time.Duration) []Estado {
	res := make([]Estado, len(servers))
	var wg sync.WaitGroup
	for i, s := range servers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = Probe(s, timeout)
		}()
	}
	wg.Wait()
	return res
}

func statusPath() string { return filepath.Join(cacheDir(), "status.json") }

func clave(s Server) string { return s.Host + ":" + s.Port }

// LoadStatus devuelve el último estado conocido (de la sonda anterior), para
// pintar la lista al instante mientras se refresca en segundo plano.
func LoadStatus() map[string]Estado {
	m := map[string]Estado{}
	if b, err := os.ReadFile(statusPath()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func SaveStatus(servers []Server, est []Estado) {
	m := map[string]Estado{}
	for i, s := range servers {
		m[clave(s)] = est[i]
	}
	os.MkdirAll(cacheDir(), 0o700)
	if b, err := json.Marshal(m); err == nil {
		os.WriteFile(statusPath(), b, 0o600)
	}
}

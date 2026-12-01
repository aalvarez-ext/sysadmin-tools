package main

import (
	"net"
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

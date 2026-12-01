package main

import (
	"bufio"
	"os"
	"os/user"
	"path/filepath"
	"strings"
)

// Server es una sesión de ~/.ssh/config (un bloque Host sin comodines).
type Server struct {
	Alias string
	Otros []string
	User  string
	Host  string
	Port  string
	Key   string
}

func sshDir() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".ssh")
}

func currentUser() string {
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return "root"
}

// splitDirective separa "Clave valor" o "Clave=valor".
func splitDirective(line string) (string, []string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", nil
	}
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return strings.ToLower(line), nil
	}
	key := strings.ToLower(line[:i])
	rest := strings.TrimLeft(line[i:], " \t=")
	return key, strings.Fields(rest)
}

func configFiles() []string {
	return configFilesFrom(filepath.Join(sshDir(), "config"), map[string]bool{})
}

// configFilesFrom sigue las directivas Include (relativas a ~/.ssh).
func configFilesFrom(path string, seen map[string]bool) []string {
	if seen[path] {
		return nil
	}
	seen[path] = true
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	out := []string{path}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v := splitDirective(sc.Text())
		if k != "include" {
			continue
		}
		for _, pat := range v {
			if strings.HasPrefix(pat, "~/") {
				h, _ := os.UserHomeDir()
				pat = filepath.Join(h, pat[2:])
			} else if !filepath.IsAbs(pat) {
				pat = filepath.Join(sshDir(), pat)
			}
			m, _ := filepath.Glob(pat)
			for _, p := range m {
				out = append(out, configFilesFrom(p, seen)...)
			}
		}
	}
	return out
}

// LoadServers lee todos los archivos de configuración y devuelve los
// servidores sin duplicados (mismo user@host:puerto = una sola sesión).
func LoadServers() []Server {
	var all []Server
	used := map[string]bool{} // ssh usa el primer bloque que coincide
	seen := map[string]bool{}
	for _, file := range configFiles() {
		all = append(all, parseFile(file, used, seen)...)
	}
	return all
}

func parseFile(path string, used, seen map[string]bool) []Server {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var out []Server
	var cur *Server
	flush := func() {
		if cur == nil || cur.Alias == "" {
			cur = nil
			return
		}
		id := cur.User + "@" + cur.Host + ":" + cur.Port
		if !seen[id] {
			seen[id] = true
			out = append(out, *cur)
		}
		cur = nil
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v := splitDirective(sc.Text())
		switch k {
		case "host":
			flush()
			s := &Server{User: currentUser(), Port: "22"}
			for _, n := range v {
				if strings.ContainsAny(n, "*?!") || n == "github.com" || used[n] {
					continue
				}
				used[n] = true
				if s.Alias == "" {
					s.Alias = n
				} else {
					s.Otros = append(s.Otros, n)
				}
			}
			s.Host = s.Alias
			cur = s
		case "match":
			flush()
		case "hostname":
			if cur != nil && len(v) > 0 {
				cur.Host = v[0]
			}
		case "user":
			if cur != nil && len(v) > 0 {
				cur.User = v[0]
			}
		case "port":
			if cur != nil && len(v) > 0 {
				cur.Port = v[0]
			}
		case "identityfile":
			if cur != nil && len(v) > 0 && cur.Key == "" {
				cur.Key = v[0]
			}
		}
	}
	flush()
	return out
}

func Find(servers []Server, name string) (Server, bool) {
	for _, s := range servers {
		if s.Alias == name {
			return s, true
		}
		for _, o := range s.Otros {
			if o == name {
				return s, true
			}
		}
	}
	return Server{}, false
}

// Entorno deduce PROD / TEST / DESA a partir de los nombres.
func (s Server) Entorno() string {
	n := s.Alias + " " + strings.Join(s.Otros, " ")
	switch {
	case strings.Contains(n, "prod"):
		return "PROD"
	case strings.Contains(n, "test"):
		return "TEST"
	case strings.Contains(n, "desa"), strings.Contains(n, "dev"):
		return "DESA"
	}
	return "----"
}

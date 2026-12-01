package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// entry describe un archivo o enlace dentro de un directorio.
type entry struct {
	path string // ruta absoluta
	mode fs.FileMode
	size int64
}

// Item es el resultado de comparar una ruta relativa en ambos lados.
type Item struct {
	Path   string `json:"path"`
	Status string `json:"status"` // same | diff | onlyA | onlyB | error
	SizeA  int64  `json:"sizeA"`
	SizeB  int64  `json:"sizeB"`
	Note   string `json:"note,omitempty"`
}

// Result agrupa todo lo que la UI necesita tras comparar.
type Result struct {
	Items    []Item         `json:"items"`
	Warnings []string       `json:"warnings"`
	FileMode bool           `json:"fileMode"` // true si se compararon dos archivos sueltos
	Counts   map[string]int `json:"counts"`
}

// Compare compara dos directorios (o dos archivos) y devuelve el resultado.
func Compare(a, b string, excludes []string) (*Result, error) {
	sa, err := os.Stat(a)
	if err != nil {
		return nil, err
	}
	sb, err := os.Stat(b)
	if err != nil {
		return nil, err
	}
	res := &Result{Warnings: []string{}, Counts: map[string]int{}}

	if !sa.IsDir() && !sb.IsDir() {
		res.FileMode = true
		it := Item{Path: filepath.Base(a), SizeA: sa.Size(), SizeB: sb.Size()}
		if filepath.Base(a) != filepath.Base(b) {
			it.Path = filepath.Base(a) + " ↔ " + filepath.Base(b)
		}
		classify(&it, entry{a, sa.Mode(), sa.Size()}, entry{b, sb.Mode(), sb.Size()})
		res.Items = []Item{it}
		res.Counts[it.Status]++
		return res, nil
	}
	if sa.IsDir() != sb.IsDir() {
		return nil, fmt.Errorf("no se puede comparar un directorio con un archivo")
	}

	ma := walk(a, excludes, &res.Warnings)
	mb := walk(b, excludes, &res.Warnings)
	set := map[string]struct{}{}
	for k := range ma {
		set[k] = struct{}{}
	}
	for k := range mb {
		set[k] = struct{}{}
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		ea, inA := ma[k]
		eb, inB := mb[k]
		it := Item{Path: filepath.ToSlash(k)}
		switch {
		case inA && !inB:
			it.Status, it.SizeA = "onlyA", ea.size
		case !inA && inB:
			it.Status, it.SizeB = "onlyB", eb.size
		default:
			it.SizeA, it.SizeB = ea.size, eb.size
			classify(&it, ea, eb)
		}
		res.Items = append(res.Items, it)
		res.Counts[it.Status]++
	}
	return res, nil
}

func classify(it *Item, a, b entry) {
	eq, why, err := equal(a, b)
	switch {
	case err != nil:
		it.Status, it.Note = "error", err.Error()
	case eq:
		it.Status = "same"
	default:
		it.Status, it.Note = "diff", why
	}
}

// walk devuelve un mapa ruta-relativa -> entry para todo lo que no sea directorio.
func walk(root string, excludes []string, warnings *[]string) map[string]entry {
	root = filepath.Clean(root)
	out := map[string]entry{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			*warnings = append(*warnings, err.Error())
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			return nil
		}
		if excluded(rel, excludes) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			*warnings = append(*warnings, err.Error())
			return nil
		}
		out[rel] = entry{path: p, mode: info.Mode(), size: info.Size()}
		return nil
	})
	return out
}

func excluded(rel string, patterns []string) bool {
	for _, pat := range patterns {
		if ok, _ := filepath.Match(pat, filepath.Base(rel)); ok {
			return true
		}
		if ok, _ := filepath.Match(pat, rel); ok {
			return true
		}
	}
	return false
}

// equal compara dos entradas; devuelve el motivo si difieren.
func equal(a, b entry) (bool, string, error) {
	aLink := a.mode&fs.ModeSymlink != 0
	bLink := b.mode&fs.ModeSymlink != 0
	if aLink || bLink {
		if aLink != bLink {
			return false, "uno es enlace simbólico y el otro no", nil
		}
		ta, err := os.Readlink(a.path)
		if err != nil {
			return false, "", err
		}
		tb, err := os.Readlink(b.path)
		if err != nil {
			return false, "", err
		}
		if ta != tb {
			return false, fmt.Sprintf("enlace apunta a %q vs %q", ta, tb), nil
		}
		return true, "", nil
	}
	if a.size != b.size {
		return false, fmt.Sprintf("tamaño %d vs %d", a.size, b.size), nil
	}
	ha, err := hash(a.path)
	if err != nil {
		return false, "", err
	}
	hb, err := hash(b.path)
	if err != nil {
		return false, "", err
	}
	if ha != hb {
		return false, "contenido distinto", nil
	}
	return true, "", nil
}

func hash(path string) ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

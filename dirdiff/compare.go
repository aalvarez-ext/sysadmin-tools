package main

import (
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"sync"
)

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
	Remote   bool           `json:"remote"`   // alguno de los lados está en un servidor
	Counts   map[string]int `json:"counts"`
}

// Compare compara dos directorios (o dos archivos), locales o remotos por SSH.
func Compare(a, b string, excludes []string) (*Result, error) {
	sa, sb := ParseSide(a), ParseSide(b)
	dirA, sizeA, err := sa.Stat()
	if err != nil {
		return nil, fmt.Errorf("A: %w", err)
	}
	dirB, sizeB, err := sb.Stat()
	if err != nil {
		return nil, fmt.Errorf("B: %w", err)
	}
	res := &Result{Warnings: []string{}, Counts: map[string]int{}, Remote: sa.Remote() || sb.Remote()}

	var ma, mb map[string]entry
	switch {
	case !dirA && !dirB:
		res.FileMode = true
		ma = map[string]entry{"": {size: sizeA}}
		mb = map[string]entry{"": {size: sizeB}}
	case dirA != dirB:
		return nil, fmt.Errorf("no se puede comparar un directorio con un archivo")
	default:
		var errA, errB error
		var wa, wb []string
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); ma, errA = sa.List(excludes, &wa) }()
		go func() { defer wg.Done(); mb, errB = sb.List(excludes, &wb) }()
		wg.Wait()
		if errA != nil {
			return nil, fmt.Errorf("A: %w", errA)
		}
		if errB != nil {
			return nil, fmt.Errorf("B: %w", errB)
		}
		res.Warnings = append(append(res.Warnings, wa...), wb...)
	}

	res.Items = compareEntries(sa, sb, ma, mb)
	if res.FileMode {
		it := &res.Items[0]
		it.Path = baseName(a)
		if baseName(a) != baseName(b) {
			it.Path = baseName(a) + " ↔ " + baseName(b)
		}
	}
	for _, it := range res.Items {
		res.Counts[it.Status]++
	}
	return res, nil
}

func compareEntries(sa, sb Side, ma, mb map[string]entry) []Item {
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

	items := make([]Item, len(keys))
	var needHash []string // mismo tamaño en ambos lados: hay que comparar contenido
	idx := map[string]int{}
	for i, k := range keys {
		ea, inA := ma[k]
		eb, inB := mb[k]
		it := Item{Path: k, SizeA: ea.size, SizeB: eb.size}
		switch {
		case inA && !inB:
			it.Status = "onlyA"
		case !inA && inB:
			it.Status = "onlyB"
		case ea.symlink || eb.symlink:
			switch {
			case ea.symlink != eb.symlink:
				it.Status, it.Note = "diff", "uno es enlace simbólico y el otro no"
			case ea.link != eb.link:
				it.Status, it.Note = "diff", fmt.Sprintf("enlace apunta a %q vs %q", ea.link, eb.link)
			default:
				it.Status = "same"
			}
		case ea.size != eb.size:
			it.Status, it.Note = "diff", fmt.Sprintf("tamaño %d vs %d", ea.size, eb.size)
		default:
			needHash = append(needHash, k)
			idx[k] = i
		}
		items[i] = it
	}
	if len(needHash) == 0 {
		return items
	}

	var ha, hb map[string]string
	var errA, errB error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); ha, errA = sa.Hash(needHash) }()
	go func() { defer wg.Done(); hb, errB = sb.Hash(needHash) }()
	wg.Wait()
	for _, k := range needHash {
		it := &items[idx[k]]
		switch {
		case errA != nil:
			it.Status, it.Note = "error", "A: "+errA.Error()
		case errB != nil:
			it.Status, it.Note = "error", "B: "+errB.Error()
		case ha[k] == "" || hb[k] == "":
			it.Status, it.Note = "error", "sin permiso de lectura (o no se pudo leer) en uno de los lados"
		case ha[k] == hb[k]:
			it.Status = "same"
		default:
			it.Status, it.Note = "diff", "contenido distinto"
		}
	}
	return items
}

func excluded(rel string, patterns []string) bool {
	for _, pat := range patterns {
		if ok, _ := matchGlob(pat, baseOf(rel)); ok {
			return true
		}
		if ok, _ := matchGlob(pat, rel); ok {
			return true
		}
	}
	return false
}

func matchGlob(pat, name string) (bool, error) { return filepath.Match(pat, name) }
func baseOf(rel string) string                 { return path.Base(filepath.ToSlash(rel)) }

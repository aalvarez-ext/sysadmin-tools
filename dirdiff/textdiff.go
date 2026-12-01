package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
)

const (
	contextLines = 3
	maxDPCells   = 16_000_000 // límite de memoria para el LCS
)

type op struct {
	kind byte // ' ', '-', '+'
	line string
	aIdx int // líneas de A consumidas antes de esta operación
	bIdx int // líneas de B consumidas antes de esta operación
}

// textDiff devuelve un diff estilo unified entre dos archivos, con cada línea
// prefijada con indent. Si son binarios o demasiado grandes, devuelve un aviso.
func textDiff(pathA, pathB, indent string) string {
	da, err := os.ReadFile(pathA)
	if err != nil {
		return indent + "(no se pudo leer A: " + err.Error() + ")\n"
	}
	db, err := os.ReadFile(pathB)
	if err != nil {
		return indent + "(no se pudo leer B: " + err.Error() + ")\n"
	}
	if bytes.IndexByte(da, 0) >= 0 || bytes.IndexByte(db, 0) >= 0 {
		return indent + "(archivo binario, sin diff de texto)\n"
	}
	a, b := splitLines(string(da)), splitLines(string(db))
	ops, ok := computeOps(a, b)
	if !ok {
		return indent + "(archivos demasiado grandes para diff línea a línea)\n"
	}
	return formatHunks(ops, indent)
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// computeOps calcula la secuencia de ediciones usando LCS (tras recortar
// prefijo y sufijo comunes).
func computeOps(a, b []string) ([]op, bool) {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	n, m := len(ma), len(mb)
	if (n+1)*(m+1) > maxDPCells {
		return nil, false
	}

	// dp[i][j] = largo del LCS de ma[i:] y mb[j:]
	w := m + 1
	dp := make([]int32, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if ma[i] == mb[j] {
				dp[i*w+j] = dp[(i+1)*w+j+1] + 1
			} else if dp[(i+1)*w+j] >= dp[i*w+j+1] {
				dp[i*w+j] = dp[(i+1)*w+j]
			} else {
				dp[i*w+j] = dp[i*w+j+1]
			}
		}
	}

	var ops []op
	ai, bi := 0, 0
	emit := func(k byte, line string) {
		ops = append(ops, op{kind: k, line: line, aIdx: ai, bIdx: bi})
		switch k {
		case ' ':
			ai++
			bi++
		case '-':
			ai++
		case '+':
			bi++
		}
	}
	for ai < pre {
		emit(' ', a[ai])
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && ma[i] == mb[j]:
			emit(' ', ma[i])
			i++
			j++
		case i < n && (j == m || dp[(i+1)*w+j] >= dp[i*w+j+1]):
			emit('-', ma[i])
			i++
		default:
			emit('+', mb[j])
			j++
		}
	}
	for _, l := range a[len(a)-suf:] {
		emit(' ', l)
	}
	return ops, true
}

func formatHunks(ops []op, indent string) string {
	var sb strings.Builder
	n := len(ops)
	i := 0
	for i < n {
		// buscar el siguiente cambio
		for i < n && ops[i].kind == ' ' {
			i++
		}
		if i >= n {
			break
		}
		start := max(i-contextLines, 0)
		end := i
		// extender mientras haya cambios dentro de la ventana de contexto
		for k := i; k < n; k++ {
			if ops[k].kind != ' ' {
				end = k
			} else if k-end > 2*contextLines {
				break
			}
		}
		stop := min(end+contextLines+1, n)

		var aCount, bCount int
		for _, o := range ops[start:stop] {
			if o.kind != '+' {
				aCount++
			}
			if o.kind != '-' {
				bCount++
			}
		}
		fmt.Fprintf(&sb, "%s@@ -%d,%d +%d,%d @@\n", indent, ops[start].aIdx+1, aCount, ops[start].bIdx+1, bCount)
		for _, o := range ops[start:stop] {
			fmt.Fprintf(&sb, "%s%c%s\n", indent, o.kind, o.line)
		}
		i = stop
	}
	return sb.String()
}

package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// editReq reúne los campos de todas las peticiones de escritura.
type editReq struct {
	A, B     string
	Path     string
	FileMode bool
	Dir      string // toA | toB (hacia dónde se escribe)
	Block    int
	ExpectA  string
	ExpectB  string
	Side     string // a | b (save)
	Content  string
	Crlf     bool
	Expect   string
	ID       string
}

func (s *server) addRoots(paths ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range paths {
		s.roots[filepath.Clean(p)] = true
	}
}

func (s *server) isRoot(p string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.roots[filepath.Clean(p)]
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// target resuelve de forma segura la ruta a escribir para un lado ("a" o "b"):
// la raíz debe haber sido comparada, la ruta relativa no puede salirse de ella
// (ni vía "..", ni vía enlaces simbólicos) y el destino no puede ser un enlace.
func (s *server) target(a, b, rel string, fileMode bool, side string) (string, error) {
	if isRemoteSpec(a) || isRemoteSpec(b) {
		return "", fmt.Errorf("la edición no está disponible con rutas remotas (SSH)")
	}
	root := a
	if side == "b" {
		root = b
	} else if side != "a" {
		return "", fmt.Errorf("lado inválido")
	}
	if !s.isRoot(root) {
		return "", fmt.Errorf("esa ruta no forma parte de la comparación actual")
	}
	if fileMode {
		if li, err := os.Lstat(root); err == nil && li.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%s es un enlace simbólico", root)
		}
		return root, nil
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if rel == "" || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("ruta inválida")
	}
	tgt := filepath.Join(root, clean)
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	p := tgt
	for {
		if _, err := os.Lstat(p); err == nil {
			break
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
		p = parent
	}
	realP, err := filepath.EvalSymlinks(p)
	if err != nil || !within(realRoot, realP) {
		return "", fmt.Errorf("la ruta sale del directorio comparado")
	}
	if li, err := os.Lstat(tgt); err == nil && li.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s es un enlace simbólico; no se edita", clean)
	}
	return tgt, nil
}

func shaHex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// readSide lee un archivo; si no existe devuelve sha "none".
func readSide(path string) (data []byte, sha string, exists bool, err error) {
	st, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, "none", false, nil
	}
	if err != nil {
		return nil, "", false, err
	}
	if st.IsDir() {
		return nil, "", false, fmt.Errorf("%s es un directorio", path)
	}
	if st.Size() > maxDiffBytes {
		return nil, "", false, errTooBig
	}
	data, err = os.ReadFile(path)
	if err != nil {
		return nil, "", false, err
	}
	return data, shaHex(data), true, nil
}

// ---------- respaldos ----------

type backupMeta struct {
	Target  string      `json:"target"`
	Existed bool        `json:"existed"`
	Mode    os.FileMode `json:"mode"`
}

var backupID = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9a-f]{6}$`)

func backupRoot() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".dirdiff", "backups")
}

// makeBackup guarda el estado actual de target (o que no existía) para poder deshacer.
func makeBackup(target string) (string, error) {
	rnd := make([]byte, 3)
	rand.Read(rnd)
	id := time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(rnd)
	dir := filepath.Join(backupRoot(), id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	meta := backupMeta{Target: target, Mode: 0o644}
	if data, err := os.ReadFile(target); err == nil {
		meta.Existed = true
		if st, err := os.Stat(target); err == nil {
			meta.Mode = st.Mode().Perm()
		}
		if err := os.WriteFile(filepath.Join(dir, "file"), data, 0o600); err != nil {
			return "", err
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	mb, _ := json.Marshal(meta)
	return id, os.WriteFile(filepath.Join(dir, "meta.json"), mb, 0o600)
}

func writeTarget(target string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, data, perm) // si existe conserva dueño y permisos
}

// ---------- handlers ----------

func (s *server) editGuard(h func(w http.ResponseWriter, req *editReq)) http.HandlerFunc {
	return s.guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
			return
		}
		if !s.edit {
			http.Error(w, "edición deshabilitada: inicia dirdiff con -edit", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		var req editReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "petición inválida", http.StatusBadRequest)
			return
		}
		h(w, &req)
	})
}

func (s *server) apiConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"edit": s.edit, "public": s.public, "ssh": true, "sudo": useSudo})
}

// apiFile devuelve el contenido de un lado para abrirlo en el editor.
func (s *server) apiFile(w http.ResponseWriter, r *http.Request) {
	if !s.edit {
		http.Error(w, "edición deshabilitada: inicia dirdiff con -edit", http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	tgt, err := s.target(q.Get("a"), q.Get("b"), q.Get("path"), q.Has("file"), q.Get("side"))
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	data, sha, exists, err := readSide(tgt)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	if bytes.IndexByte(data, 0) >= 0 {
		fail(w, http.StatusBadRequest, fmt.Errorf("archivo binario: no se puede editar como texto"))
		return
	}
	crlf := bytes.Contains(data, []byte("\r\n"))
	writeJSON(w, map[string]any{
		"content": strings.ReplaceAll(string(data), "\r\n", "\n"),
		"sha":     sha, "exists": exists, "crlf": crlf, "path": tgt,
	})
}

func (s *server) apiSave(w http.ResponseWriter, req *editReq) {
	tgt, err := s.target(req.A, req.B, req.Path, req.FileMode, req.Side)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	_, sha, _, err := readSide(tgt)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	if req.Expect != "" && req.Expect != sha {
		fail(w, http.StatusConflict, fmt.Errorf("el archivo cambió en disco desde que lo abriste; ciérralo y vuelve a abrirlo"))
		return
	}
	content := req.Content
	if req.Crlf {
		content = strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\n", "\r\n")
	}
	id, err := makeBackup(tgt)
	if err != nil {
		fail(w, http.StatusInternalServerError, fmt.Errorf("no pude crear el respaldo: %w", err))
		return
	}
	if err := writeTarget(tgt, []byte(content), 0o644); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "backup": id, "sha": shaHex([]byte(content))})
}

// applyBlock reconstruye el contenido del archivo destino aplicando solo el
// bloque indicado desde el lado origen. Los demás bloques se mantienen tal cual.
func applyBlock(rows []Row, block int, toB bool, crlf, trailingNL bool) (string, bool) {
	var out []string
	bi, found := -1, false
	prevNon := false
	for _, r := range rows {
		non := r.K != "eq"
		if non && !prevNon {
			bi++
		}
		prevNon = non
		if !non {
			out = append(out, r.L)
			continue
		}
		chosen := bi == block
		if chosen {
			found = true
		}
		if toB == chosen { // toma el lado izquierdo (A)
			if r.K != "add" {
				out = append(out, r.L)
			}
		} else if r.K != "del" {
			out = append(out, r.R)
		}
	}
	sep := "\n"
	if crlf {
		sep = "\r\n"
	}
	res := strings.Join(out, sep)
	if trailingNL && len(out) > 0 {
		res += sep
	}
	return res, found
}

func (s *server) apiApply(w http.ResponseWriter, req *editReq) {
	pa, err := s.target(req.A, req.B, req.Path, req.FileMode, "a")
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	pb, err := s.target(req.A, req.B, req.Path, req.FileMode, "b")
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	da, shaA, _, errA := readSide(pa)
	db, shaB, _, errB := readSide(pb)
	if errA != nil || errB != nil {
		fail(w, http.StatusInternalServerError, fmt.Errorf("no pude leer los archivos: %v %v", errA, errB))
		return
	}
	if (req.ExpectA != "" && req.ExpectA != shaA) || (req.ExpectB != "" && req.ExpectB != shaB) {
		fail(w, http.StatusConflict, fmt.Errorf("los archivos cambiaron en disco desde la comparación; vuelve a comparar"))
		return
	}
	if bytes.IndexByte(da, 0) >= 0 || bytes.IndexByte(db, 0) >= 0 {
		fail(w, http.StatusBadRequest, fmt.Errorf("archivo binario"))
		return
	}
	ops, ok := computeOps(splitLines(string(da)), splitLines(string(db)))
	if !ok {
		fail(w, http.StatusBadRequest, errTooBig)
		return
	}
	toB := req.Dir == "toB"
	if !toB && req.Dir != "toA" {
		fail(w, http.StatusBadRequest, fmt.Errorf("dirección inválida"))
		return
	}
	tgt, tdata, sdata := pa, da, db
	if toB {
		tgt, tdata, sdata = pb, db, da
	}
	ref := tdata
	if len(ref) == 0 {
		ref = sdata
	}
	crlf := bytes.Contains(ref, []byte("\r\n"))
	trailing := bytes.HasSuffix(ref, []byte("\n"))
	content, found := applyBlock(opsToRows(ops), req.Block, toB, crlf, trailing)
	if !found {
		fail(w, http.StatusBadRequest, fmt.Errorf("bloque inexistente; vuelve a comparar"))
		return
	}
	id, err := makeBackup(tgt)
	if err != nil {
		fail(w, http.StatusInternalServerError, fmt.Errorf("no pude crear el respaldo: %w", err))
		return
	}
	if err := writeTarget(tgt, []byte(content), 0o644); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "backup": id})
}

// apiCopy copia el archivo completo de un lado al otro.
func (s *server) apiCopy(w http.ResponseWriter, req *editReq) {
	src, dst := "a", "b"
	if req.Dir == "toA" {
		src, dst = "b", "a"
	} else if req.Dir != "toB" {
		fail(w, http.StatusBadRequest, fmt.Errorf("dirección inválida"))
		return
	}
	ps, err := s.target(req.A, req.B, req.Path, req.FileMode, src)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	pd, err := s.target(req.A, req.B, req.Path, req.FileMode, dst)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	sdata, ssha, sexists, err := readSide(ps)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	if !sexists {
		fail(w, http.StatusBadRequest, fmt.Errorf("el archivo origen no existe"))
		return
	}
	_, dsha, _, err := readSide(pd)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	expSrc, expDst := req.ExpectA, req.ExpectB
	if src == "b" {
		expSrc, expDst = req.ExpectB, req.ExpectA
	}
	if (expSrc != "" && expSrc != ssha) || (expDst != "" && expDst != dsha) {
		fail(w, http.StatusConflict, fmt.Errorf("los archivos cambiaron en disco desde la comparación; vuelve a comparar"))
		return
	}
	perm := os.FileMode(0o644)
	if st, err := os.Stat(ps); err == nil {
		perm = st.Mode().Perm()
	}
	id, err := makeBackup(pd)
	if err != nil {
		fail(w, http.StatusInternalServerError, fmt.Errorf("no pude crear el respaldo: %w", err))
		return
	}
	if err := writeTarget(pd, sdata, perm); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "backup": id})
}

// apiRestore deshace una operación usando su respaldo.
func (s *server) apiRestore(w http.ResponseWriter, req *editReq) {
	if !backupID.MatchString(req.ID) {
		fail(w, http.StatusBadRequest, fmt.Errorf("id inválido"))
		return
	}
	dir := filepath.Join(backupRoot(), req.ID)
	mb, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		fail(w, http.StatusNotFound, fmt.Errorf("respaldo no encontrado"))
		return
	}
	var meta backupMeta
	if json.Unmarshal(mb, &meta) != nil {
		fail(w, http.StatusInternalServerError, fmt.Errorf("respaldo dañado"))
		return
	}
	if meta.Existed {
		data, err := os.ReadFile(filepath.Join(dir, "file"))
		if err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		if err := writeTarget(meta.Target, data, meta.Mode); err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
	} else if err := os.Remove(meta.Target); err != nil && !os.IsNotExist(err) {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

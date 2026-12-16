package vault

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const fileVersion = 1

type fileState struct {
	Version int      `json:"version"`
	Entries []record `json:"entries"`
}

// Store menyimpan entry per workspace di <dataDir>/vault/<workspaceId>.json.
// Metadata plaintext; setiap nilai tersegel per-field (AAD = ws|id|field).
type Store struct {
	mu     sync.Mutex
	dir    string
	sealer Sealer
}

// NewStore membuat Store tanpa I/O.
func NewStore(dataDir string, s Sealer) *Store {
	return &Store{dir: filepath.Join(dataDir, "vault"), sealer: s}
}

func (s *Store) path(ws string) (string, error) {
	if !validWorkspaceID(ws) {
		return "", fmt.Errorf("%w: workspaceId", ErrInvalid)
	}
	return filepath.Join(s.dir, ws+".json"), nil
}

func aadFor(ws, id, field string) []byte { return []byte(ws + "|" + id + "|" + field) }

func (s *Store) load(ws string) (fileState, error) {
	p, err := s.path(ws)
	if err != nil {
		return fileState{}, err
	}
	st := fileState{Version: fileVersion, Entries: []record{}}
	raw, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return st, nil
		}
		return fileState{}, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return st, nil
	}
	if jerr := json.Unmarshal(raw, &st); jerr != nil {
		bak := p + ".bak"
		if rerr := os.Rename(p, bak); rerr != nil {
			return fileState{}, fmt.Errorf("berkas vault rusak dan tidak bisa dicadangkan: %v", rerr)
		}
		log.Printf("vault: %s rusak; dicadangkan ke %s", filepath.Base(p), filepath.Base(bak))
		return fileState{Version: fileVersion, Entries: []record{}}, nil
	}
	if st.Version > fileVersion {
		return fileState{}, fmt.Errorf("berkas vault versi %d lebih baru dari yang didukung (%d)", st.Version, fileVersion)
	}
	if st.Entries == nil {
		st.Entries = []record{}
	}
	return st, nil
}

func (s *Store) save(ws string, st fileState) error {
	p, err := s.path(ws)
	if err != nil {
		return err
	}
	st.Version = fileVersion
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(p, "vault-", data)
}

func atomicWrite(path, prefix string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), prefix+"*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(e error) error { tmp.Close(); os.Remove(name); return e }
	if err := os.Chmod(name, 0o600); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// List mengembalikan semua entry (metadata saja).
func (s *Store) List(ws string) ([]record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load(ws)
	if err != nil {
		return nil, err
	}
	return st.Entries, nil
}

// Find mencari entry berdasarkan nama (normal) atau ID.
func (s *Store) Find(ws, nameOrID string) (record, error) {
	l, err := s.List(ws)
	if err != nil {
		return record{}, err
	}
	n := NormalizeName(nameOrID)
	for _, r := range l {
		if r.Name == n || r.ID == nameOrID {
			return r, nil
		}
	}
	return record{}, ErrNotFound
}

func validateInput(in Input) error {
	if len(in.Name) > maxNameLen || !nameRe.MatchString(in.Name) {
		return fmt.Errorf("%w: nama harus huruf kecil/angka/titik/strip/garis bawah (maks %d)", ErrInvalid, maxNameLen)
	}
	if len(in.Description) > maxDescLen {
		return fmt.Errorf("%w: deskripsi terlalu panjang (maks %d)", ErrInvalid, maxDescLen)
	}
	if in.Kind != "" && !validKinds[in.Kind] {
		return fmt.Errorf("%w: jenis tidak dikenal", ErrInvalid)
	}
	for f, v := range in.Fields {
		if !fieldRe.MatchString(f) || len(f) > maxNameLen {
			return fmt.Errorf("%w: nama field tidak valid", ErrInvalid)
		}
		if len(v) > maxValueLen {
			return fmt.Errorf("%w: nilai terlalu besar (maks %d byte)", ErrInvalid, maxValueLen)
		}
	}
	return nil
}

func newID() string {
	const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	b := make([]byte, 16)
	ms := uint64(time.Now().UnixMilli())
	for i := 0; i < 6; i++ {
		b[i] = byte(ms >> (8 * (5 - i)))
	}
	_, _ = rand.Read(b[6:])
	out := make([]byte, 26)
	var acc uint32
	bits, idx := 0, 25
	for i := 15; i >= 0; i-- {
		acc |= uint32(b[i]) << bits
		bits += 8
		for bits >= 5 && idx >= 0 {
			out[idx] = crockford[acc&31]
			acc >>= 5
			bits -= 5
			idx--
		}
	}
	for idx >= 0 {
		out[idx] = crockford[acc&31]
		acc >>= 5
		idx--
	}
	return string(out)
}

// Upsert membuat entry (ID kosong) atau mengubahnya. Mengembalikan record baru
// dan true bila entry baru dibuat.
func (s *Store) Upsert(ws string, in Input) (record, bool, error) {
	in.Name = NormalizeName(in.Name)
	if err := validateInput(in); err != nil {
		return record{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load(ws)
	if err != nil {
		return record{}, false, err
	}
	idx := -1
	for i, r := range st.Entries {
		if in.ID != "" && r.ID == in.ID {
			idx = i
		} else if r.Name == in.Name && (in.ID == "" || r.ID != in.ID) {
			return record{}, false, fmt.Errorf("%w: nama sudah dipakai", ErrInvalid)
		}
	}
	if in.ID != "" && idx < 0 {
		return record{}, false, ErrNotFound
	}
	now := time.Now().UTC()
	created := idx < 0
	var r record
	if created {
		r = record{ID: newID(), CreatedAt: now, Fields: map[string]string{}, RequireConfirm: true}
		if in.Kind == "" {
			in.Kind = KindSecret
		}
	} else {
		r = st.Entries[idx]
		// salin map agar kegagalan di tengah tidak mengubah state
		f := make(map[string]string, len(r.Fields))
		for k, v := range r.Fields {
			f[k] = v
		}
		r.Fields = f
	}
	r.Name, r.Description, r.UpdatedAt = in.Name, in.Description, now
	if in.Kind != "" {
		r.Kind = in.Kind
	}
	if in.RequireConfirm != nil {
		r.RequireConfirm = *in.RequireConfirm
	}
	if in.ConfirmRun != nil {
		r.ConfirmRun = *in.ConfirmRun
	}
	for _, f := range in.RemoveFields {
		delete(r.Fields, f)
	}
	for f, v := range in.Fields {
		if v == "" {
			if _, ok := r.Fields[f]; !ok {
				r.Fields[f] = "" // field kosong (belum diisi)
			}
			continue
		}
		sealed, err := s.sealer.Seal([]byte(v), aadFor(ws, r.ID, f))
		if err != nil {
			return record{}, false, errors.New("gagal mengenkripsi nilai")
		}
		r.Fields[f] = base64.StdEncoding.EncodeToString(sealed)
	}
	if len(r.Fields) > maxFields {
		return record{}, false, fmt.Errorf("%w: terlalu banyak field", ErrInvalid)
	}
	if created {
		st.Entries = append(st.Entries, r)
	} else {
		st.Entries[idx] = r
	}
	if err := s.save(ws, st); err != nil {
		return record{}, false, err
	}
	return r, created, nil
}

// Delete menghapus entry berdasarkan ID.
func (s *Store) Delete(ws, id string) (record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load(ws)
	if err != nil {
		return record{}, err
	}
	for i, r := range st.Entries {
		if r.ID == id {
			st.Entries = append(st.Entries[:i:i], st.Entries[i+1:]...)
			return r, s.save(ws, st)
		}
	}
	return record{}, ErrNotFound
}

// DeleteWorkspace menghapus seluruh vault sebuah workspace.
func (s *Store) DeleteWorkspace(ws string) error {
	p, err := s.path(ws)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// reveal membuka satu nilai. Internal: dipakai Manager untuk Get/Run saja,
// TIDAK PERNAH diekspos ke IPC/UI.
func (s *Store) reveal(ws string, r record, field string) (string, error) {
	field = strings.ToLower(field)
	if field == "" {
		field = DefaultField
		if _, ok := r.Fields[field]; !ok && len(r.Fields) == 1 {
			for k := range r.Fields {
				field = k
			}
		}
	}
	field = strings.ToLower(field)
	enc, ok := r.Fields[field]
	if !ok {
		return "", fmt.Errorf("%w: field %q tidak ada", ErrNotFound, field)
	}
	if enc == "" {
		return "", fmt.Errorf("%w: field %q belum diisi", ErrNotFound, field)
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", errSealFormat
	}
	pt, err := s.sealer.Open(raw, aadFor(ws, r.ID, field))
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

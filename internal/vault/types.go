package vault

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

// Error sentinel. Pesan galat TIDAK PERNAH memuat nilai secret.
var (
	ErrNotFound = errors.New("entry vault tidak ditemukan")
	ErrInvalid  = errors.New("masukan vault tidak valid")
	ErrDenied   = errors.New("akses vault ditolak")
)

// Kind adalah jenis entry (informasi saja).
const (
	KindSecret   = "secret"
	KindPassword = "password"
	KindToken    = "token"
	KindEnv      = "env"
	KindNote     = "note"
)

var validKinds = map[string]bool{KindSecret: true, KindPassword: true, KindToken: true, KindEnv: true, KindNote: true}

// DefaultField adalah nama field bila entry hanya punya satu nilai.
const DefaultField = "value"

const (
	maxNameLen  = 64
	maxDescLen  = 280
	maxValueLen = 64 * 1024
	maxFields   = 16
)

var (
	nameRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	fieldRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	wsIDRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// record adalah satu entry di disk. Fields berisi nilai TERSEGEL (base64).
type record struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Description    string            `json:"description,omitempty"`
	Kind           string            `json:"kind"`
	RequireConfirm bool              `json:"requireConfirm"` // vault_get minta persetujuan per akses
	ConfirmRun     bool              `json:"confirmRun"`     // vault_run minta persetujuan per akses
	Fields         map[string]string `json:"fields"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

// FieldView adalah satu field tanpa nilai.
type FieldView struct {
	Name     string `json:"name"`
	HasValue bool   `json:"hasValue"`
}

// View adalah bentuk entry yang boleh keluar ke UI: tanpa nilai.
type View struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	Description    string      `json:"description"`
	Kind           string      `json:"kind"`
	RequireConfirm bool        `json:"requireConfirm"`
	ConfirmRun     bool        `json:"confirmRun"`
	Fields         []FieldView `json:"fields"`
	CreatedAt      time.Time   `json:"createdAt"`
	UpdatedAt      time.Time   `json:"updatedAt"`
}

// Input adalah permintaan buat/ubah entry. Nilai hanya masuk, tak pernah keluar.
// Pada update: field yang tidak disebut atau bernilai "" tidak diubah;
// RemoveFields menghapus field.
type Input struct {
	ID             string            `json:"id,omitempty"`
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	Kind           string            `json:"kind"`
	RequireConfirm *bool             `json:"requireConfirm,omitempty"`
	ConfirmRun     *bool             `json:"confirmRun,omitempty"`
	Fields         map[string]string `json:"fields,omitempty"`
	RemoveFields   []string          `json:"removeFields,omitempty"`
}

// AgentEntry adalah yang dilihat agent lewat vault_list.
type AgentEntry struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Kind        string   `json:"kind"`
	Fields      []string `json:"fields"`
}

func (r record) view() View {
	v := View{ID: r.ID, Name: r.Name, Description: r.Description, Kind: r.Kind,
		RequireConfirm: r.RequireConfirm, ConfirmRun: r.ConfirmRun,
		Fields: []FieldView{}, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	for _, n := range sortedKeys(r.Fields) {
		v.Fields = append(v.Fields, FieldView{Name: n, HasValue: r.Fields[n] != ""})
	}
	return v
}

func (r record) agentEntry() AgentEntry {
	return AgentEntry{Name: r.Name, Description: r.Description, Kind: r.Kind, Fields: sortedKeys(r.Fields)}
}

// NormalizeName membuang awalan namespace ("vault/", "kekkai/", "@Vault/") dan
// mengecilkan huruf; dipakai agar rujukan @Vault/xxx maupun "xxx" sama-sama jalan.
func NormalizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "@")
	for _, a := range Aliases {
		s = strings.TrimPrefix(s, a+"/")
	}
	return s
}

func validWorkspaceID(id string) bool { return wsIDRe.MatchString(id) }

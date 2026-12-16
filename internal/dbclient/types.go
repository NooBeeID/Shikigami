// Package dbclient adalah klien database ringan (PostgreSQL, MySQL/MariaDB, SQL Server,
// Oracle, MongoDB, Redis): penyimpanan koneksi, penjelajah skema, eksekusi query dengan guard
// (read-only, batas baris, timeout, batas ukuran respons), dan riwayat query.
// Semua driver Go murni (tanpa cgo) supaya daemon tetap bisa di-cross-compile.
package dbclient

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Kind adalah jenis database.
type Kind string

const (
	KindPostgres Kind = "postgres"
	KindMySQL    Kind = "mysql"
	KindMongo    Kind = "mongodb"
	KindRedis    Kind = "redis"
	KindMSSQL    Kind = "sqlserver"
	KindOracle   Kind = "oracle"
	KindSQLite   Kind = "sqlite"

	// Keluarga: memakai driver dan dialek jenis induknya (lihat Kind.base).
	KindMariaDB   Kind = "mariadb"
	KindTiDB      Kind = "tidb"
	KindCockroach Kind = "cockroachdb"
)

// base memetakan anggota keluarga ke jenis induk yang menentukan driver dan dialek SQL.
func (k Kind) base() Kind {
	switch k {
	case KindMariaDB, KindTiDB:
		return KindMySQL
	case KindCockroach:
		return KindPostgres
	}
	return k
}

// Batas dan nilai bawaan.
const (
	DefaultRowLimit   = 500
	MaxRowLimit       = 10000
	DefaultTimeoutSec = 30
	MaxTimeoutSec     = 600
	MaxResultBytes    = 8 << 20  // total ukuran sel hasil dalam satu respons
	MaxCellBytes      = 64 << 10 // ukuran satu sel/dokumen sebelum dipotong
	TruncMarker       = "… [terpotong]"
)

// Connection adalah koneksi tersimpan (termasuk rahasia; tidak pernah dikirim ke UI).
type Connection struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       Kind   `json:"kind"`
	Host       string `json:"host,omitempty"`
	Port       int    `json:"port,omitempty"`
	User       string `json:"user,omitempty"`
	Password   string `json:"password,omitempty"`
	Database   string `json:"database,omitempty"` // Redis: indeks DB ("0"); Oracle: service name ("sid:XE" = SID)
	TLS        bool   `json:"tls,omitempty"`
	TLSSkipVer bool   `json:"tlsSkipVerify,omitempty"`
	URI        string `json:"uri,omitempty"` // Mongo/Redis; dianggap rahasia
	AllowWrite bool   `json:"allowWrite"`    // false = read-only (bawaan)
	RowLimit   int    `json:"rowLimit,omitempty"`
	TimeoutSec int    `json:"timeoutSec,omitempty"`
}

// View adalah bentuk koneksi yang aman dikirim ke UI: tanpa password dan URI mentah.
type View struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        Kind   `json:"kind"`
	Host        string `json:"host,omitempty"`
	Port        int    `json:"port,omitempty"`
	User        string `json:"user,omitempty"`
	Database    string `json:"database,omitempty"`
	TLS         bool   `json:"tls"`
	TLSSkipVer  bool   `json:"tlsSkipVerify"`
	HasPassword bool   `json:"hasPassword"`
	HasURI      bool   `json:"hasUri"`
	URIPreview  string `json:"uriPreview,omitempty"` // URI dengan password disamarkan
	ReadOnly    bool   `json:"readOnly"`
	RowLimit    int    `json:"rowLimit"`
	TimeoutSec  int    `json:"timeoutSec"`
}

// ToView menyamarkan rahasia.
func (c Connection) ToView() View {
	return View{
		ID: c.ID, Name: c.Name, Kind: c.Kind, Host: c.Host, Port: c.Port, User: c.User,
		Database: c.Database, TLS: c.TLS, TLSSkipVer: c.TLSSkipVer,
		HasPassword: c.Password != "", HasURI: c.URI != "", URIPreview: maskURI(c.URI),
		ReadOnly: !c.AllowWrite, RowLimit: c.rowLimit(), TimeoutSec: c.timeoutSec(),
	}
}

func (c Connection) rowLimit() int {
	switch {
	case c.RowLimit <= 0:
		return DefaultRowLimit
	case c.RowLimit > MaxRowLimit:
		return MaxRowLimit
	}
	return c.RowLimit
}

func (c Connection) timeoutSec() int {
	switch {
	case c.TimeoutSec <= 0:
		return DefaultTimeoutSec
	case c.TimeoutSec > MaxTimeoutSec:
		return MaxTimeoutSec
	}
	return c.TimeoutSec
}

// Input adalah masukan upsert dari UI. Password/URI kosong = pertahankan yang lama
// (saat edit); ClearPassword/ClearURI menghapusnya secara eksplisit.
type Input struct {
	Connection
	ReadOnly      *bool `json:"readOnly,omitempty"` // nil: baru = true, edit = tidak berubah
	ClearPassword bool  `json:"clearPassword,omitempty"`
	ClearURI      bool  `json:"clearUri,omitempty"`
}

// ErrNotFound dikembalikan bila koneksi tidak ada.
var ErrNotFound = errors.New("koneksi tidak ditemukan")

// DefaultPort mengembalikan port bawaan tiap jenis.
func DefaultPort(k Kind) int {
	switch k {
	case KindPostgres:
		return 5432
	case KindMySQL:
		return 3306
	case KindMongo:
		return 27017
	case KindRedis:
		return 6379
	case KindMSSQL:
		return 1433
	case KindOracle:
		return 1521
	case KindMariaDB:
		return 3306
	case KindTiDB:
		return 4000
	case KindCockroach:
		return 26257
	}
	return 0
}

func validKind(k Kind) bool {
	switch k {
	case KindPostgres, KindMySQL, KindMongo, KindRedis, KindMSSQL, KindOracle, KindSQLite, KindMariaDB, KindTiDB, KindCockroach:
		return true
	}
	return false
}

// Normalize merapikan dan memvalidasi koneksi (ID diisi bila kosong).
func Normalize(c Connection) (Connection, error) {
	c.Name = strings.TrimSpace(c.Name)
	c.Host = strings.TrimSpace(c.Host)
	c.User = strings.TrimSpace(c.User)
	c.Database = strings.TrimSpace(c.Database)
	c.URI = strings.TrimSpace(c.URI)
	if c.Name == "" {
		return c, errors.New("nama koneksi wajib diisi")
	}
	if len([]rune(c.Name)) > 60 {
		return c, errors.New("nama koneksi maksimal 60 karakter")
	}
	if !validKind(c.Kind) {
		return c, fmt.Errorf("jenis database %q tidak dikenal; pilih postgres, mysql, mariadb, tidb, cockroachdb, sqlserver, oracle, sqlite, mongodb, atau redis", c.Kind)
	}
	if c.URI != "" && c.Kind != KindMongo && c.Kind != KindRedis {
		return c, errors.New("URI mentah hanya didukung untuk MongoDB dan Redis")
	}
	if c.URI != "" {
		if err := checkURIScheme(c.Kind, c.URI); err != nil {
			return c, err
		}
	} else if c.Kind == KindSQLite {
		// File lokal: tanpa host/port/kredensial.
		if c.Database == "" {
			return c, errors.New("path file database SQLite wajib diisi")
		}
		c.Host, c.Port, c.User, c.Password, c.TLS, c.TLSSkipVer = "", 0, "", "", false, false
	} else {
		if c.Host == "" {
			c.Host = "localhost"
		}
		if strings.ContainsAny(c.Host, " /\\@?#") {
			return c, errors.New("host tidak valid")
		}
		if c.Port == 0 {
			c.Port = DefaultPort(c.Kind)
		}
		if c.Port < 1 || c.Port > 65535 {
			return c, errors.New("port harus 1-65535")
		}
	}
	if c.Kind == KindRedis && c.Database != "" {
		for _, r := range c.Database {
			if r < '0' || r > '9' {
				return c, errors.New("database Redis harus berupa angka (indeks DB)")
			}
		}
	}
	if c.RowLimit < 0 || c.RowLimit > MaxRowLimit {
		return c, fmt.Errorf("batas baris harus 1-%d", MaxRowLimit)
	}
	if c.TimeoutSec < 0 || c.TimeoutSec > MaxTimeoutSec {
		return c, fmt.Errorf("timeout harus 1-%d detik", MaxTimeoutSec)
	}
	if c.ID == "" {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			return c, err
		}
		c.ID = hex.EncodeToString(b)
	}
	return c, nil
}

func checkURIScheme(k Kind, uri string) error {
	l := strings.ToLower(uri)
	switch k {
	case KindMongo:
		if !strings.HasPrefix(l, "mongodb://") && !strings.HasPrefix(l, "mongodb+srv://") {
			return errors.New("URI MongoDB harus diawali mongodb:// atau mongodb+srv://")
		}
	case KindRedis:
		if !strings.HasPrefix(l, "redis://") && !strings.HasPrefix(l, "rediss://") {
			return errors.New("URI Redis harus diawali redis:// atau rediss://")
		}
	}
	return nil
}

// ---- kontrak driver ----

// BrowseReq meminta daftar objek. Op: databases | schemas | tables | columns |
// collections | keys | value.
type BrowseReq struct {
	Op       string `json:"op"`
	Database string `json:"database,omitempty"`
	Schema   string `json:"schema,omitempty"`
	Table    string `json:"table,omitempty"` // tabel / koleksi / key
	Pattern  string `json:"pattern,omitempty"`
	Cursor   string `json:"cursor,omitempty"`
	Count    int    `json:"count,omitempty"`
}

// Item adalah satu objek hasil penjelajahan.
type Item struct {
	Name string         `json:"name"`
	Kind string         `json:"kind"` // database schema table view column collection key
	Meta map[string]any `json:"meta,omitempty"`
}

// BrowseResult adalah hasil penjelajahan.
type BrowseResult struct {
	Items      []Item `json:"items"`
	NextCursor string `json:"nextCursor,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
}

// MongoQuery adalah query Mongo terstruktur; Filter/Projection/Sort/Pipeline berupa JSON.
type MongoQuery struct {
	Collection string `json:"collection"`
	Mode       string `json:"mode,omitempty"` // find (bawaan) | aggregate
	Filter     string `json:"filter,omitempty"`
	Projection string `json:"projection,omitempty"`
	Sort       string `json:"sort,omitempty"`
	Skip       int64  `json:"skip,omitempty"`
	Pipeline   string `json:"pipeline,omitempty"`
}

// QueryReq adalah permintaan query dari UI.
type QueryReq struct {
	ConnectionID string      `json:"connectionId"`
	Database     string      `json:"database,omitempty"` // Redis: indeks DB
	Text         string      `json:"text,omitempty"`     // SQL atau perintah Redis
	Mongo        *MongoQuery `json:"mongo,omitempty"`
	Limit        int         `json:"limit,omitempty"`
	QueryID      string      `json:"queryId,omitempty"` // untuk db.query.cancel
	Offset       int         `json:"offset,omitempty"`  // jarak halaman Mongo/SQL (belum dipakai SQL)

	// Diisi manager, bukan dari UI.
	readOnly bool
	timeout  time.Duration
}

// ReadOnly menyatakan apakah eksekusi harus read-only.
func (q QueryReq) ReadOnly() bool { return q.readOnly }

// Timeout adalah batas waktu eksekusi.
func (q QueryReq) Timeout() time.Duration { return q.timeout }

// Column adalah kolom hasil tabel.
type Column struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

// Result adalah hasil query. NULL pada Rows berupa nil (JSON null), dibedakan dari "".
type Result struct {
	Kind        string            `json:"kind"` // table | docs | redis | status
	Columns     []Column          `json:"columns,omitempty"`
	Rows        [][]any           `json:"rows,omitempty"`
	Docs        []json.RawMessage `json:"docs,omitempty"`
	Value       any               `json:"value,omitempty"`
	RowCount    int               `json:"rowCount"`
	Truncated   bool              `json:"truncated,omitempty"`
	TruncReason string            `json:"truncReason,omitempty"`
	Affected    *int64            `json:"affected,omitempty"`
	Message     string            `json:"message,omitempty"`
	DurationMs  int64             `json:"durationMs"`
}

// Driver adalah antarmuka tunggal per jenis database. Context sudah memuat timeout;
// pembatalan context harus membatalkan eksekusi di server.
type Driver interface {
	Ping(ctx context.Context) (info string, err error)
	Browse(ctx context.Context, req BrowseReq) (*BrowseResult, error)
	Query(ctx context.Context, req QueryReq, limit int) (*Result, error)
	Close() error
}

// Factory membuat driver dari koneksi.
type Factory func(c Connection) (Driver, error)

var factories = map[Kind]Factory{}

// registerDriver dipanggil dari init() tiap berkas driver.
func registerDriver(k Kind, f Factory) { factories[k] = f }

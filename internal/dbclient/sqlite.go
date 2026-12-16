package dbclient

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // driver Go murni (tanpa cgo)
)

// SQLite: Database = path file. Mode read-only memakai mode=ro + PRAGMA query_only, jadi
// dijaga oleh SQLite sendiri (bukan hanya pemeriksaan teks). Mode tulis tidak membuat file baru.

func init() {
	registerDriver(KindSQLite, func(c Connection) (Driver, error) {
		path := filepath.ToSlash(c.Database)
		u := url.URL{Scheme: "file"}
		switch {
		case len(path) >= 2 && path[1] == ':': // C:/dir/x.db
			u.Path = "/" + path
		default:
			u.Path = path
		}
		q := url.Values{}
		if c.AllowWrite {
			q.Set("mode", "rw")
		} else {
			q.Set("mode", "ro")
			q.Add("_pragma", "query_only(1)")
		}
		q.Add("_pragma", "busy_timeout(5000)")
		q.Add("_pragma", "foreign_keys(1)")
		u.RawQuery = q.Encode()
		db, err := sql.Open("sqlite", u.String())
		if err != nil {
			return nil, errors.New("konfigurasi koneksi SQLite tidak valid")
		}
		if c.AllowWrite {
			db.SetMaxOpenConns(1) // satu penulis; hindari "database is locked" antar koneksi sendiri
		} else {
			db.SetMaxOpenConns(4)
		}
		db.SetConnMaxIdleTime(2 * time.Minute)
		return &liteDriver{c: c, db: db}, nil
	})
}

type liteDriver struct {
	c  Connection
	db *sql.DB
}

func (d *liteDriver) Close() error { return d.db.Close() }

func (d *liteDriver) Ping(ctx context.Context) (string, error) {
	var v string
	if err := d.db.QueryRowContext(ctx, "SELECT sqlite_version()").Scan(&v); err != nil {
		return "", err
	}
	// Buka file sungguhan (error "file is not a database" baru muncul saat dibaca).
	var n int
	if err := d.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("SQLite %s (%d objek)", v, n), nil
}

func (d *liteDriver) Browse(ctx context.Context, req BrowseReq) (*BrowseResult, error) {
	res := &BrowseResult{}
	db := req.Database
	if db == "" {
		db = "main"
	}
	qdb := `"` + strings.ReplaceAll(db, `"`, `""`) + `"`
	switch req.Op {
	case "databases", "schemas":
		rows, err := d.db.QueryContext(ctx, "PRAGMA database_list")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var seq int
			var name string
			var file sql.NullString
			if err := rows.Scan(&seq, &name, &file); err != nil {
				return nil, err
			}
			if name == "temp" {
				continue
			}
			res.Items = append(res.Items, Item{Name: name, Kind: "database"})
		}
		return res, rows.Err()
	case "tables":
		const maxItems = 2000
		rows, err := d.db.QueryContext(ctx, `SELECT name, type FROM `+qdb+`.sqlite_master
			WHERE type IN ('table','view') AND name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY name LIMIT ?`, maxItems+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n, t string
			if err := rows.Scan(&n, &t); err != nil {
				return nil, err
			}
			if len(res.Items) >= maxItems {
				res.Truncated = true
				break
			}
			res.Items = append(res.Items, Item{Name: n, Kind: t, Meta: map[string]any{}})
		}
		return res, rows.Err()
	case "columns":
		rows, err := d.db.QueryContext(ctx, "PRAGMA "+qdb+".table_info("+QuoteIdent(KindSQLite, req.Table)+")")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var cid, notnull, pk int
			var name, typ string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
				return nil, err
			}
			key := ""
			if pk > 0 {
				key = "PRI"
			}
			res.Items = append(res.Items, Item{Name: name, Kind: "column", Meta: map[string]any{
				"type": typ, "nullable": notnull == 0 && pk == 0, "key": key, "default": dflt.String,
			}})
		}
		return res, rows.Err()
	}
	return nil, fmt.Errorf("operasi browse %q tidak didukung untuk SQLite", req.Op)
}

func liteCell(typ string, v any) any {
	if b, ok := v.([]byte); ok && typ == "BLOB" {
		return hexCell(b)
	}
	return normalizeCell(v)
}

func (d *liteDriver) Query(ctx context.Context, req QueryReq, limit int) (*Result, error) {
	switch firstWord(req.Text) {
	case "SELECT", "WITH", "PRAGMA", "EXPLAIN", "VALUES":
		rows, err := d.db.QueryContext(ctx, req.Text)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanSQLRows(rows, limit, req.ReadOnly(), nil, liteCell)
	}
	r, err := d.db.ExecContext(ctx, req.Text)
	if err != nil {
		return nil, err
	}
	n, _ := r.RowsAffected()
	return &Result{Kind: "status", Affected: &n, Message: fmt.Sprintf("OK, %d baris terpengaruh", n)}, nil
}

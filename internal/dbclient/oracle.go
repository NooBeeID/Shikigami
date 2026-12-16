package dbclient

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	go_ora "github.com/sijms/go-ora/v2"
)

// Oracle: koneksi ke satu service (Database = service name; "sid:XE" untuk SID lama).
// Tidak ada "database" sebagai tingkat penjelajahan; akar pohon adalah schema (user).
// Driver go-ora murni Go (tanpa Oracle Instant Client). Belum didukung: wallet/TNS alias.

func init() {
	registerDriver(KindOracle, func(c Connection) (Driver, error) {
		opts := map[string]string{
			"CONNECTION TIMEOUT": "10",
			"LOB FETCH":          "PRE", // CLOB/BLOB kecil dibaca langsung bersama baris
			"PROGRAM":            "shikigami",
		}
		service := c.Database
		if rest, ok := strings.CutPrefix(strings.ToLower(service), "sid:"); ok {
			opts["SID"] = strings.TrimSpace(service[len(service)-len(rest):])
			service = ""
		}
		if c.TLS {
			opts["SSL"] = "true"
			if c.TLSSkipVer {
				opts["SSL VERIFY"] = "false"
			}
		}
		dsn := go_ora.BuildUrl(c.Host, c.Port, service, c.User, c.Password, opts)
		db, err := sql.Open("oracle", dsn)
		if err != nil {
			return nil, errors.New("konfigurasi koneksi Oracle tidak valid")
		}
		db.SetMaxOpenConns(4)
		db.SetMaxIdleConns(2)
		db.SetConnMaxIdleTime(2 * time.Minute)
		return &oraDriver{c: c, db: db}, nil
	})
}

type oraDriver struct {
	c  Connection
	db *sql.DB
}

func (d *oraDriver) Close() error { return d.db.Close() }

func (d *oraDriver) Ping(ctx context.Context) (string, error) {
	var v string
	if err := d.db.QueryRowContext(ctx, `SELECT banner FROM v$version WHERE ROWNUM = 1`).Scan(&v); err != nil {
		// v$version bisa tidak terbaca; cukup buktikan koneksi dan login berhasil.
		if err2 := d.db.QueryRowContext(ctx, `SELECT 'Oracle' FROM dual`).Scan(&v); err2 != nil {
			return "", err
		}
	}
	return strings.TrimSpace(v), nil
}

func (d *oraDriver) currentSchema(ctx context.Context) (string, error) {
	var s string
	err := d.db.QueryRowContext(ctx, `SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM dual`).Scan(&s)
	return s, err
}

// oraTypeLabel merangkai tipe kolom seperti di DDL, mis. VARCHAR2(50), NUMBER(10,2).
func oraTypeLabel(name string, dataLen, charLen, prec, scale sql.NullInt64, charUsed string) string {
	switch strings.ToUpper(name) {
	case "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR":
		if charUsed == "C" && charLen.Valid && charLen.Int64 > 0 {
			return fmt.Sprintf("%s(%d CHAR)", name, charLen.Int64)
		}
		if dataLen.Valid && dataLen.Int64 > 0 {
			return fmt.Sprintf("%s(%d)", name, dataLen.Int64)
		}
	case "RAW":
		if dataLen.Valid {
			return fmt.Sprintf("RAW(%d)", dataLen.Int64)
		}
	case "NUMBER":
		switch {
		case prec.Valid && scale.Valid && scale.Int64 != 0:
			return fmt.Sprintf("NUMBER(%d,%d)", prec.Int64, scale.Int64)
		case prec.Valid:
			return fmt.Sprintf("NUMBER(%d)", prec.Int64)
		}
	}
	return name
}

func (d *oraDriver) owner(ctx context.Context, req BrowseReq) (string, error) {
	switch {
	case req.Schema != "":
		return req.Schema, nil
	case req.Database != "" && req.Database != d.c.Database:
		return req.Database, nil
	}
	return d.currentSchema(ctx)
}

func (d *oraDriver) Browse(ctx context.Context, req BrowseReq) (*BrowseResult, error) {
	res := &BrowseResult{}
	const maxItems = 2000
	switch req.Op {
	case "databases", "schemas":
		cur, _ := d.currentSchema(ctx)
		rows, err := d.db.QueryContext(ctx, `SELECT username, oracle_maintained FROM all_users ORDER BY username`)
		if err != nil {
			// Oracle 11g tidak punya ORACLE_MAINTAINED.
			rows, err = d.db.QueryContext(ctx, `SELECT username, 'N' FROM all_users ORDER BY username`)
			if err != nil {
				return nil, err
			}
		}
		defer rows.Close()
		for rows.Next() {
			var n, sys string
			if err := rows.Scan(&n, &sys); err != nil {
				return nil, err
			}
			res.Items = append(res.Items, Item{Name: n, Kind: "schema", Meta: map[string]any{"system": sys == "Y", "current": n == cur}})
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rank := func(it Item) int {
			switch {
			case it.Meta["current"] == true:
				return 0
			case it.Meta["system"] == true:
				return 2
			}
			return 1
		}
		sort.SliceStable(res.Items, func(i, j int) bool { return rank(res.Items[i]) < rank(res.Items[j]) })
		return res, nil
	case "tables":
		owner, err := d.owner(ctx, req)
		if err != nil {
			return nil, err
		}
		trows, err := d.db.QueryContext(ctx, `SELECT * FROM (SELECT table_name, num_rows FROM all_tables
			WHERE owner = :1 AND nested = 'NO' AND table_name NOT LIKE 'BIN$%' ORDER BY table_name) WHERE ROWNUM <= :2`, owner, maxItems+1)
		if err != nil {
			return nil, err
		}
		defer trows.Close()
		for trows.Next() {
			var n string
			var est sql.NullInt64
			if err := trows.Scan(&n, &est); err != nil {
				return nil, err
			}
			if len(res.Items) >= maxItems {
				res.Truncated = true
				break
			}
			it := Item{Name: n, Kind: "table", Meta: map[string]any{}}
			if est.Valid {
				it.Meta["estRows"] = est.Int64
			}
			res.Items = append(res.Items, it)
		}
		if err := trows.Err(); err != nil {
			return nil, err
		}
		vrows, err := d.db.QueryContext(ctx, `SELECT * FROM (SELECT view_name FROM all_views WHERE owner = :1 ORDER BY view_name) WHERE ROWNUM <= :2`, owner, maxItems+1)
		if err != nil {
			return nil, err
		}
		defer vrows.Close()
		for vrows.Next() {
			var n string
			if err := vrows.Scan(&n); err != nil {
				return nil, err
			}
			if len(res.Items) >= maxItems {
				res.Truncated = true
				break
			}
			res.Items = append(res.Items, Item{Name: n, Kind: "view", Meta: map[string]any{}})
		}
		return res, vrows.Err()
	case "columns":
		owner, err := d.owner(ctx, req)
		if err != nil {
			return nil, err
		}
		keys := map[string]string{}
		krows, err := d.db.QueryContext(ctx, `SELECT cc.column_name, cons.constraint_type
			FROM all_constraints cons JOIN all_cons_columns cc ON cc.owner = cons.owner AND cc.constraint_name = cons.constraint_name
			WHERE cons.owner = :1 AND cons.table_name = :2 AND cons.constraint_type IN ('P','U')`, owner, req.Table)
		if err == nil {
			for krows.Next() {
				var col, typ string
				if krows.Scan(&col, &typ) == nil {
					if typ == "P" {
						keys[col] = "PRI"
					} else if keys[col] == "" {
						keys[col] = "UNI"
					}
				}
			}
			krows.Close()
		}
		rows, err := d.db.QueryContext(ctx, `SELECT column_name, data_type, data_length, char_length, data_precision, data_scale, char_used, nullable
			FROM all_tab_columns WHERE owner = :1 AND table_name = :2 ORDER BY column_id`, owner, req.Table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n, t, nullable string
			var dataLen, charLen, prec, scale sql.NullInt64
			var charUsed sql.NullString
			if err := rows.Scan(&n, &t, &dataLen, &charLen, &prec, &scale, &charUsed, &nullable); err != nil {
				return nil, err
			}
			res.Items = append(res.Items, Item{Name: n, Kind: "column", Meta: map[string]any{
				"type": oraTypeLabel(t, dataLen, charLen, prec, scale, charUsed.String), "nullable": nullable == "Y", "key": keys[n],
			}})
		}
		return res, rows.Err()
	}
	return nil, fmt.Errorf("operasi browse %q tidak didukung untuk Oracle", req.Op)
}

// oraCell mengubah nilai driver menurut tipe kolom Oracle.
func oraCell(typ string, v any) any {
	switch x := v.(type) {
	case []byte:
		switch typ {
		case "RAW", "LONGRAW", "LONG RAW", "BLOB", "BFILE":
			return hexCell(x)
		}
	case time.Time:
		switch {
		case typ == "DATE":
			return x.Format("2006-01-02 15:04:05")
		case strings.Contains(typ, "TIME ZONE") || strings.HasSuffix(typ, "TZ") || strings.Contains(typ, "TZ_"):
			return x.Format(time.RFC3339Nano)
		case strings.HasPrefix(typ, "TIMESTAMP"):
			return x.Format("2006-01-02 15:04:05.999999999")
		}
	}
	return normalizeCell(v)
}

func (d *oraDriver) Query(ctx context.Context, req QueryReq, limit int) (*Result, error) {
	conn, err := d.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	// Database pada Oracle berarti schema aktif; nilai yang sama dengan service name diabaikan.
	if req.Database != "" && req.Database != d.c.Database {
		var orig string
		if err := conn.QueryRowContext(ctx, `SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM dual`).Scan(&orig); err != nil {
			return nil, err
		}
		if _, err := conn.ExecContext(ctx, `ALTER SESSION SET CURRENT_SCHEMA = `+QuoteIdent(KindOracle, req.Database)); err != nil {
			return nil, err
		}
		// Sesi dikembalikan ke schema semula karena koneksi akan dipakai ulang dari pool.
		defer func() {
			rctx, c := context.WithTimeout(context.Background(), 5*time.Second)
			defer c()
			_, _ = conn.ExecContext(rctx, `ALTER SESSION SET CURRENT_SCHEMA = `+QuoteIdent(KindOracle, orig))
		}()
	}

	first := firstWord(req.Text)
	isRows := first == "SELECT" || first == "WITH"

	if req.ReadOnly() {
		// go-ora tidak mendukung TxOptions.ReadOnly; SET TRANSACTION harus pernyataan pertama transaksi.
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, "SET TRANSACTION READ ONLY"); err != nil {
			return nil, err
		}
		rows, err := tx.QueryContext(ctx, req.Text)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanSQLRows(rows, limit, true, nil, oraCell)
	}

	if !isRows {
		r, err := conn.ExecContext(ctx, req.Text)
		if err != nil {
			return nil, err
		}
		n, _ := r.RowsAffected()
		return &Result{Kind: "status", Affected: &n, Message: fmt.Sprintf("OK, %d baris terpengaruh", n)}, nil
	}
	rows, err := conn.QueryContext(ctx, req.Text)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSQLRows(rows, limit, false, nil, oraCell)
}

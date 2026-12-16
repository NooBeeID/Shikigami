package dbclient

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

func init() {
	newMySQL := func(c Connection) (Driver, error) {
		cfg := mysql.NewConfig()
		cfg.User = c.User
		cfg.Passwd = c.Password
		cfg.Net = "tcp"
		cfg.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
		cfg.DBName = c.Database
		cfg.Timeout = 10 * time.Second
		cfg.AllowAllFiles = false // LOAD DATA LOCAL tetap mati
		cfg.AllowCleartextPasswords = false
		if c.TLS {
			cfg.TLS = &tls.Config{ServerName: c.Host, InsecureSkipVerify: c.TLSSkipVer, MinVersion: tls.VersionTLS12}
		}
		conn, err := mysql.NewConnector(cfg)
		if err != nil {
			return nil, errors.New("konfigurasi koneksi MySQL tidak valid")
		}
		db := sql.OpenDB(conn)
		db.SetMaxOpenConns(4)
		db.SetMaxIdleConns(2)
		db.SetConnMaxIdleTime(2 * time.Minute)
		return &myDriver{c: c, db: db}, nil
	}
	for _, k := range []Kind{KindMySQL, KindMariaDB, KindTiDB} {
		registerDriver(k, newMySQL)
	}
}

type myDriver struct {
	c  Connection
	db *sql.DB
}

func (d *myDriver) Close() error { return d.db.Close() }

func (d *myDriver) Ping(ctx context.Context) (string, error) {
	var v string
	if err := d.db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&v); err != nil {
		return "", err
	}
	if strings.Contains(strings.ToLower(v), "tidb") {
		return "TiDB " + v, nil
	}
	if strings.Contains(strings.ToLower(v), "mariadb") {
		return "MariaDB " + v, nil
	}
	return "MySQL " + v, nil
}

var mysqlSystemDBs = map[string]bool{"information_schema": true, "mysql": true, "performance_schema": true, "sys": true}

func (d *myDriver) Browse(ctx context.Context, req BrowseReq) (*BrowseResult, error) {
	res := &BrowseResult{}
	const maxItems = 2000
	switch req.Op {
	case "databases", "schemas":
		rows, err := d.db.QueryContext(ctx, "SHOW DATABASES")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				return nil, err
			}
			res.Items = append(res.Items, Item{Name: n, Kind: "database", Meta: map[string]any{"system": mysqlSystemDBs[strings.ToLower(n)]}})
		}
		return res, rows.Err()
	case "tables":
		db := req.Database
		if db == "" {
			db = req.Schema
		}
		if db == "" {
			return nil, errors.New("database wajib diisi")
		}
		rows, err := d.db.QueryContext(ctx, `SELECT TABLE_NAME, TABLE_TYPE, TABLE_ROWS FROM information_schema.TABLES
			WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME LIMIT ?`, db, maxItems+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n, t string
			var est sql.NullInt64
			if err := rows.Scan(&n, &t, &est); err != nil {
				return nil, err
			}
			if len(res.Items) >= maxItems {
				res.Truncated = true
				break
			}
			it := Item{Name: n, Kind: "table", Meta: map[string]any{}}
			if strings.Contains(strings.ToUpper(t), "VIEW") {
				it.Kind = "view"
			} else if est.Valid {
				it.Meta["estRows"] = est.Int64
			}
			res.Items = append(res.Items, it)
		}
		return res, rows.Err()
	case "columns":
		db := req.Database
		if db == "" {
			db = req.Schema
		}
		rows, err := d.db.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_KEY, COLUMN_DEFAULT, EXTRA
			FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, db, req.Table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n, t, nullable, key, extra string
			var def sql.NullString
			if err := rows.Scan(&n, &t, &nullable, &key, &def, &extra); err != nil {
				return nil, err
			}
			k := map[string]string{"PRI": "PRI", "UNI": "UNI", "MUL": "IDX"}[key]
			res.Items = append(res.Items, Item{Name: n, Kind: "column", Meta: map[string]any{
				"type": t, "nullable": strings.EqualFold(nullable, "YES"), "key": k, "default": def.String, "extra": extra,
			}})
		}
		return res, rows.Err()
	}
	return nil, fmt.Errorf("operasi browse %q tidak didukung untuk MySQL", req.Op)
}

// kill membatalkan query yang sedang jalan di server lewat koneksi lain.
func (d *myDriver) kill(id int64) {
	kctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = d.db.ExecContext(kctx, fmt.Sprintf("KILL QUERY %d", id))
}

func myNative(typ string, raw []byte) any {
	t := strings.ToUpper(strings.TrimPrefix(strings.ToUpper(typ), "UNSIGNED "))
	switch t {
	case "TINYINT", "SMALLINT", "MEDIUMINT", "INT", "INTEGER", "BIGINT", "YEAR":
		if strings.HasPrefix(strings.ToUpper(typ), "UNSIGNED") {
			if u, err := strconv.ParseUint(string(raw), 10, 64); err == nil {
				return safeUint(u)
			}
		} else if i, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
			return safeInt(i)
		}
	case "FLOAT", "DOUBLE":
		if f, err := strconv.ParseFloat(string(raw), 64); err == nil {
			return safeFloat(f)
		}
	}
	return bytesToCell(raw)
}

func isRowStmt(first string) bool {
	switch first {
	case "SELECT", "WITH", "SHOW", "EXPLAIN", "DESCRIBE", "DESC", "VALUES", "TABLE", "CALL", "HELP", "ANALYZE", "CHECK", "OPTIMIZE", "REPAIR":
		return true
	}
	return false
}

func (d *myDriver) Query(ctx context.Context, req QueryReq, limit int) (*Result, error) {
	conn, err := d.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	var connID int64
	if err := conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&connID); err != nil {
		return nil, err
	}
	// Pembatalan/timeout context harus benar-benar menghentikan query di server.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			d.kill(connID)
		case <-done:
		}
	}()

	if req.Database != "" {
		if _, err := conn.ExecContext(ctx, "USE "+QuoteIdent(KindMySQL, req.Database)); err != nil {
			return nil, err
		}
	}
	// Batas waktu sisi server sebagai sabuk pengaman (MySQL ms, MariaDB detik); galat diabaikan.
	_, _ = conn.ExecContext(ctx, fmt.Sprintf("SET SESSION max_execution_time = %d", req.Timeout().Milliseconds()))
	_, _ = conn.ExecContext(ctx, fmt.Sprintf("SET SESSION max_statement_time = %d", int(req.Timeout().Seconds())))

	// TiDB hanya menyediakan START TRANSACTION READ ONLY sebagai noop (ditolak secara bawaan),
	// jadi di sana read-only hanya dijaga PrepareSQL.
	if req.ReadOnly() && d.c.Kind != KindTiDB {
		if _, err := conn.ExecContext(ctx, "START TRANSACTION READ ONLY"); err != nil {
			return nil, err
		}
		defer func() {
			rctx, c := context.WithTimeout(context.Background(), 5*time.Second)
			defer c()
			_, _ = conn.ExecContext(rctx, "ROLLBACK")
		}()
	}

	if !isRowStmt(firstWord(req.Text)) {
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
	cts, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	res := &Result{Kind: "table", Columns: make([]Column, len(cts)), Rows: [][]any{}}
	types := make([]string, len(cts))
	for i, ct := range cts {
		types[i] = ct.DatabaseTypeName()
		res.Columns[i] = Column{Name: ct.Name(), Type: strings.ToLower(types[i])}
	}
	bud := newBudget()
	capped := false
	raws := make([]sql.RawBytes, len(cts))
	dest := make([]any, len(cts))
	for i := range raws {
		dest[i] = &raws[i]
	}
	for rows.Next() {
		if capped {
			continue // mode tulis: kuras sisa
		}
		if len(res.Rows) >= limit || bud.exhausted() {
			capped = true
			res.Truncated = true
			res.TruncReason = fmt.Sprintf("hasil dipotong pada %d baris", len(res.Rows))
			if bud.exhausted() {
				res.TruncReason = "hasil dipotong: melewati batas ukuran respons"
			}
			if req.ReadOnly() {
				d.kill(connID)
				break
			}
			continue
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := make([]any, len(raws))
		for i, b := range raws {
			if b == nil {
				row[i] = nil
				continue
			}
			cell, sz, cut := capCell(myNative(types[i], b))
			if cut {
				res.Truncated = true
				res.TruncReason = "sebagian sel panjang dipotong"
			}
			bud.take(sz)
			row[i] = cell
		}
		res.Rows = append(res.Rows, row)
	}
	if err := rows.Err(); err != nil && !(capped && req.ReadOnly()) {
		return nil, err
	}
	res.RowCount = len(res.Rows)
	return res, nil
}

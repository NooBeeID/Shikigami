package dbclient

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgconn/ctxwatch"
	"github.com/jackc/pgx/v5/pgxpool"
)

func init() {
	newPG := func(c Connection) (Driver, error) { return &pgDriver{c: c, pools: map[string]*pgxpool.Pool{}}, nil }
	for _, k := range []Kind{KindPostgres, KindCockroach} {
		registerDriver(k, newPG)
	}
}

type pgDriver struct {
	c     Connection
	mu    sync.Mutex
	pools map[string]*pgxpool.Pool // kunci: nama database
}

func (d *pgDriver) defaultDB() string {
	if d.c.Database != "" {
		return d.c.Database
	}
	return "postgres"
}

func (d *pgDriver) pool(ctx context.Context, db string) (*pgxpool.Pool, error) {
	if db == "" {
		db = d.defaultDB()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.pools[db]; ok {
		return p, nil
	}
	u := url.URL{Scheme: "postgres", Host: net.JoinHostPort(d.c.Host, strconv.Itoa(d.c.Port)), Path: "/" + db}
	if d.c.User != "" {
		if d.c.Password != "" {
			u.User = url.UserPassword(d.c.User, d.c.Password)
		} else {
			u.User = url.User(d.c.User)
		}
	}
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		return nil, errors.New("konfigurasi koneksi PostgreSQL tidak valid")
	}
	cfg.ConnConfig.TLSConfig = nil
	cfg.ConnConfig.Fallbacks = nil
	if d.c.TLS {
		cfg.ConnConfig.TLSConfig = &tls.Config{ServerName: d.c.Host, InsecureSkipVerify: d.c.TLSSkipVer, MinVersion: tls.VersionTLS12}
	}
	cfg.ConnConfig.ConnectTimeout = 10 * time.Second
	cfg.ConnConfig.RuntimeParams["application_name"] = "shikigami"
	// Pembatalan context harus mengirim CancelRequest ke server (bukan sekadar memutus socket).
	cfg.ConnConfig.BuildContextWatcherHandler = func(pc *pgconn.PgConn) ctxwatch.Handler {
		return &pgconn.CancelRequestContextWatcherHandler{Conn: pc, CancelRequestDelay: 0, DeadlineDelay: 3 * time.Second}
	}
	cfg.MaxConns = 4
	cfg.MaxConnIdleTime = 2 * time.Minute
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	d.pools[db] = p
	return p, nil
}

func (d *pgDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for k, p := range d.pools {
		p.Close()
		delete(d.pools, k)
	}
	return nil
}

func (d *pgDriver) Ping(ctx context.Context) (string, error) {
	p, err := d.pool(ctx, "")
	if err != nil {
		return "", err
	}
	var v string
	if err := p.QueryRow(ctx, "SHOW server_version").Scan(&v); err != nil {
		return "", err
	}
	// CockroachDB meniru protokol PostgreSQL dan melaporkan server_version palsu.
	var full string
	if err := p.QueryRow(ctx, "SELECT version()").Scan(&full); err == nil && strings.HasPrefix(full, "CockroachDB") {
		if i := strings.Index(full, " ("); i > 0 {
			full = full[:i]
		}
		return full, nil
	}
	return "PostgreSQL " + v, nil
}

func (d *pgDriver) Browse(ctx context.Context, req BrowseReq) (*BrowseResult, error) {
	p, err := d.pool(ctx, req.Database)
	if err != nil {
		return nil, err
	}
	res := &BrowseResult{}
	const maxItems = 2000
	switch req.Op {
	case "databases":
		rows, err := p.Query(ctx, `SELECT datname FROM pg_database WHERE NOT datistemplate AND datallowconn ORDER BY datname`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				return nil, err
			}
			res.Items = append(res.Items, Item{Name: n, Kind: "database"})
		}
		return res, rows.Err()
	case "schemas":
		rows, err := p.Query(ctx, `SELECT nspname FROM pg_namespace
			WHERE nspname NOT LIKE 'pg\_toast%' AND nspname NOT LIKE 'pg\_temp%'
			ORDER BY (nspname IN ('pg_catalog','information_schema')), nspname`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				return nil, err
			}
			res.Items = append(res.Items, Item{Name: n, Kind: "schema", Meta: map[string]any{"system": n == "pg_catalog" || n == "information_schema"}})
		}
		return res, rows.Err()
	case "tables":
		if req.Schema == "" {
			req.Schema = "public"
		}
		rows, err := p.Query(ctx, `SELECT c.relname, c.relkind::text, c.reltuples::bigint
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = $1 AND c.relkind IN ('r','p','v','m','f')
			ORDER BY c.relname LIMIT $2`, req.Schema, maxItems+1)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n, k string
			var est *int64 // NULL pada CockroachDB
			if err := rows.Scan(&n, &k, &est); err != nil {
				return nil, err
			}
			if len(res.Items) >= maxItems {
				res.Truncated = true
				break
			}
			kind, meta := "table", map[string]any{}
			switch k {
			case "v":
				kind = "view"
			case "m":
				kind = "view"
				meta["materialized"] = true
			}
			if est != nil && *est >= 0 && kind == "table" {
				meta["estRows"] = *est
			}
			res.Items = append(res.Items, Item{Name: n, Kind: kind, Meta: meta})
		}
		return res, rows.Err()
	case "columns":
		if req.Schema == "" {
			req.Schema = "public"
		}
		rows, err := p.Query(ctx, `SELECT a.attname, format_type(a.atttypid, a.atttypmod), NOT a.attnotnull,
			COALESCE((SELECT string_agg(DISTINCT CASE WHEN i.indisprimary THEN 'PRI' WHEN i.indisunique THEN 'UNI' ELSE 'IDX' END, ',')
			          FROM pg_index i WHERE i.indrelid = a.attrelid AND a.attnum = ANY(i.indkey)), ''),
			COALESCE(pg_get_expr(d.adbin, d.adrelid), '')
			FROM pg_attribute a
			JOIN pg_class c ON c.oid = a.attrelid
			JOIN pg_namespace n ON n.oid = c.relnamespace
			LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
			WHERE n.nspname = $1 AND c.relname = $2 AND a.attnum > 0 AND NOT a.attisdropped
			ORDER BY a.attnum`, req.Schema, req.Table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n, t, key, def string
			var nullable bool
			if err := rows.Scan(&n, &t, &nullable, &key, &def); err != nil {
				return nil, err
			}
			res.Items = append(res.Items, Item{Name: n, Kind: "column", Meta: map[string]any{"type": t, "nullable": nullable, "key": key, "default": def}})
		}
		return res, rows.Err()
	}
	return nil, fmt.Errorf("operasi browse %q tidak didukung untuk PostgreSQL", req.Op)
}

// Oid tipe yang dikonversi dari teks ke nilai JSON native.
func pgNative(oid uint32, raw string) any {
	switch oid {
	case 16: // bool
		return raw == "t"
	case 21, 23, 20, 26: // int2 int4 int8 oid
		if i, err := strconv.ParseInt(raw, 10, 64); err == nil {
			return safeInt(i)
		}
	case 700, 701: // float4 float8
		if f, err := strconv.ParseFloat(raw, 64); err == nil {
			return safeFloat(f)
		}
	}
	return raw
}

func (d *pgDriver) Query(ctx context.Context, req QueryReq, limit int) (*Result, error) {
	p, err := d.pool(ctx, req.Database)
	if err != nil {
		return nil, err
	}
	mode := pgx.ReadWrite
	if req.ReadOnly() {
		mode = pgx.ReadOnly
	}
	tx, err := p.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return nil, err
	}
	defer func() {
		rctx, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		_ = tx.Rollback(rctx)
	}()
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL statement_timeout = %d", req.Timeout().Milliseconds())); err != nil {
		return nil, err
	}

	qctx, qcancel := context.WithCancel(ctx)
	defer qcancel()
	rows, err := tx.Query(qctx, req.Text, pgx.QueryResultFormats{pgx.TextFormatCode})
	if err != nil {
		return nil, err
	}
	fds := rows.FieldDescriptions()
	res := &Result{Kind: "table", Columns: make([]Column, len(fds)), Rows: [][]any{}}
	tm := tx.Conn().TypeMap()
	oids := make([]uint32, len(fds))
	for i, fd := range fds {
		oids[i] = fd.DataTypeOID
		name := strconv.FormatUint(uint64(fd.DataTypeOID), 10)
		if t, ok := tm.TypeForOID(fd.DataTypeOID); ok {
			name = t.Name
		}
		res.Columns[i] = Column{Name: fd.Name, Type: name}
	}
	bud := newBudget()
	capped := false
	selfCancel := false
	total := 0
	for rows.Next() {
		total++
		if capped {
			continue // mode tulis: kuras sisa agar pernyataan tuntas
		}
		if total > limit || bud.exhausted() {
			capped = true
			res.Truncated = true
			res.TruncReason = fmt.Sprintf("hasil dipotong pada %d baris", len(res.Rows))
			if bud.exhausted() {
				res.TruncReason = "hasil dipotong: melewati batas ukuran respons"
			}
			if req.ReadOnly() {
				selfCancel = true
				qcancel()
				break
			}
			continue
		}
		raw := rows.RawValues()
		row := make([]any, len(raw))
		for i, b := range raw {
			if b == nil {
				row[i] = nil
				continue
			}
			cell, sz, cut := capCell(pgNative(oids[i], string(b)))
			if cut {
				res.Truncated = true
				res.TruncReason = "sebagian sel panjang dipotong"
			}
			bud.take(sz)
			row[i] = cell
		}
		res.Rows = append(res.Rows, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil && !(selfCancel && errors.Is(err, context.Canceled)) {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "57014" {
			return nil, context.DeadlineExceeded
		}
		return nil, err
	}
	res.RowCount = len(res.Rows)
	if len(fds) == 0 {
		res.Kind = "status"
		n := rows.CommandTag().RowsAffected()
		res.Affected = &n
		res.Message = rows.CommandTag().String()
		res.Rows = nil
	}
	if !selfCancel {
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(res.Message) == "" && res.Kind == "status" {
		res.Message = "OK"
	}
	return res, nil
}

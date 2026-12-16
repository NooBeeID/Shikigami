package dbclient

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
)

func init() {
	registerDriver(KindMSSQL, func(c Connection) (Driver, error) {
		q := url.Values{}
		q.Set("app name", "shikigami")
		q.Set("dial timeout", "10")
		q.Set("connection timeout", "10")
		if c.Database != "" {
			q.Set("database", c.Database)
		}
		if c.TLS {
			q.Set("encrypt", "true")
			if c.TLSSkipVer {
				q.Set("TrustServerCertificate", "true")
			}
		} else {
			// Hanya paket login yang dienkripsi; handshake-nya tetap memeriksa sertifikat server
			// (umumnya self-signed), padahal tanpa TLS tidak ada yang dilindungi oleh verifikasi itu.
			q.Set("encrypt", "false")
			q.Set("TrustServerCertificate", "true")
		}
		u := url.URL{Scheme: "sqlserver", Host: net.JoinHostPort(c.Host, strconv.Itoa(c.Port)), RawQuery: q.Encode()}
		if c.User != "" {
			u.User = url.UserPassword(c.User, c.Password)
		}
		conn, err := mssql.NewConnector(u.String())
		if err != nil {
			return nil, errors.New("konfigurasi koneksi SQL Server tidak valid")
		}
		db := sql.OpenDB(conn)
		db.SetMaxOpenConns(4)
		db.SetMaxIdleConns(2)
		db.SetConnMaxIdleTime(2 * time.Minute)
		return &msDriver{c: c, db: db}, nil
	})
}

type msDriver struct {
	c  Connection
	db *sql.DB
}

func (d *msDriver) Close() error { return d.db.Close() }

func (d *msDriver) Ping(ctx context.Context) (string, error) {
	var ver, edition sql.NullString
	err := d.db.QueryRowContext(ctx, `SELECT CONVERT(varchar(128), SERVERPROPERTY('ProductVersion')), CONVERT(varchar(128), SERVERPROPERTY('Edition'))`).Scan(&ver, &edition)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(fmt.Sprintf("SQL Server %s (%s)", ver.String, edition.String)), nil
}

func (d *msDriver) dbName(req BrowseReq) string {
	switch {
	case req.Database != "":
		return req.Database
	case d.c.Database != "":
		return d.c.Database
	}
	return "master"
}

// msTypeLabel merangkai tipe kolom seperti yang ditulis di DDL, mis. nvarchar(50), decimal(10,2).
func msTypeLabel(name string, maxLen, prec, scale int) string {
	switch strings.ToLower(name) {
	case "nvarchar", "nchar":
		if maxLen < 0 {
			return name + "(max)"
		}
		return fmt.Sprintf("%s(%d)", name, maxLen/2)
	case "varchar", "char", "varbinary", "binary":
		if maxLen < 0 {
			return name + "(max)"
		}
		return fmt.Sprintf("%s(%d)", name, maxLen)
	case "decimal", "numeric":
		return fmt.Sprintf("%s(%d,%d)", name, prec, scale)
	case "datetime2", "time", "datetimeoffset":
		return fmt.Sprintf("%s(%d)", name, scale)
	}
	return name
}

func (d *msDriver) Browse(ctx context.Context, req BrowseReq) (*BrowseResult, error) {
	res := &BrowseResult{}
	const maxItems = 2000
	switch req.Op {
	case "databases":
		rows, err := d.db.QueryContext(ctx, `SELECT name, CASE WHEN database_id <= 4 THEN 1 ELSE 0 END
			FROM sys.databases WHERE state = 0 AND HAS_DBACCESS(name) = 1 ORDER BY name`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			var sys int
			if err := rows.Scan(&n, &sys); err != nil {
				return nil, err
			}
			res.Items = append(res.Items, Item{Name: n, Kind: "database", Meta: map[string]any{"system": sys == 1}})
		}
		return res, rows.Err()
	case "schemas":
		db := QuoteIdent(KindMSSQL, d.dbName(req))
		rows, err := d.db.QueryContext(ctx, `SELECT name FROM `+db+`.sys.schemas WHERE schema_id < 16384
			ORDER BY CASE WHEN name = 'dbo' THEN 0 WHEN name IN ('sys','INFORMATION_SCHEMA','guest') THEN 2 ELSE 1 END, name`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				return nil, err
			}
			sys := n == "sys" || n == "INFORMATION_SCHEMA" || n == "guest"
			res.Items = append(res.Items, Item{Name: n, Kind: "schema", Meta: map[string]any{"system": sys}})
		}
		return res, rows.Err()
	case "tables":
		if req.Schema == "" {
			req.Schema = "dbo"
		}
		db := QuoteIdent(KindMSSQL, d.dbName(req))
		rows, err := d.db.QueryContext(ctx, fmt.Sprintf(`SELECT TOP (%d) o.name, o.type, SUM(CASE WHEN p.index_id IN (0,1) THEN p.rows ELSE 0 END)
			FROM %[2]s.sys.objects o
			JOIN %[2]s.sys.schemas s ON s.schema_id = o.schema_id
			LEFT JOIN %[2]s.sys.partitions p ON p.object_id = o.object_id AND o.type = 'U'
			WHERE s.name = @p1 AND o.type IN ('U','V') AND o.is_ms_shipped = 0
			GROUP BY o.name, o.type ORDER BY o.name`, maxItems+1, db), req.Schema)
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
			if strings.TrimSpace(t) == "V" {
				it.Kind = "view"
			} else if est.Valid {
				it.Meta["estRows"] = est.Int64
			}
			res.Items = append(res.Items, it)
		}
		return res, rows.Err()
	case "columns":
		if req.Schema == "" {
			req.Schema = "dbo"
		}
		db := QuoteIdent(KindMSSQL, d.dbName(req))
		rows, err := d.db.QueryContext(ctx, fmt.Sprintf(`SELECT c.name, ty.name, c.max_length, c.precision, c.scale, c.is_nullable,
			CASE WHEN EXISTS (SELECT 1 FROM %[1]s.sys.index_columns ic JOIN %[1]s.sys.indexes i ON i.object_id = ic.object_id AND i.index_id = ic.index_id
			                  WHERE ic.object_id = c.object_id AND ic.column_id = c.column_id AND i.is_primary_key = 1) THEN 'PRI'
			     WHEN EXISTS (SELECT 1 FROM %[1]s.sys.index_columns ic JOIN %[1]s.sys.indexes i ON i.object_id = ic.object_id AND i.index_id = ic.index_id
			                  WHERE ic.object_id = c.object_id AND ic.column_id = c.column_id AND i.is_unique = 1) THEN 'UNI'
			     ELSE '' END,
			ISNULL(dc.definition, '')
			FROM %[1]s.sys.columns c
			JOIN %[1]s.sys.types ty ON ty.user_type_id = c.user_type_id
			JOIN %[1]s.sys.objects o ON o.object_id = c.object_id
			JOIN %[1]s.sys.schemas s ON s.schema_id = o.schema_id
			LEFT JOIN %[1]s.sys.default_constraints dc ON dc.object_id = c.default_object_id
			WHERE s.name = @p1 AND o.name = @p2 ORDER BY c.column_id`, db), req.Schema, req.Table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n, t, key, def string
			var maxLen, prec, scale int
			var nullable bool
			if err := rows.Scan(&n, &t, &maxLen, &prec, &scale, &nullable, &key, &def); err != nil {
				return nil, err
			}
			res.Items = append(res.Items, Item{Name: n, Kind: "column", Meta: map[string]any{
				"type": msTypeLabel(t, maxLen, prec, scale), "nullable": nullable, "key": key, "default": def,
			}})
		}
		return res, rows.Err()
	}
	return nil, fmt.Errorf("operasi browse %q tidak didukung untuk SQL Server", req.Op)
}

// msCell mengubah nilai driver menurut tipe kolom SQL Server.
func msCell(typ string, v any) any {
	switch x := v.(type) {
	case []byte:
		switch typ {
		case "UNIQUEIDENTIFIER":
			var u mssql.UniqueIdentifier
			if err := u.Scan(x); err == nil {
				return u.String()
			}
		case "BINARY", "VARBINARY", "IMAGE", "TIMESTAMP", "ROWVERSION":
			return hexCell(x)
		}
	case time.Time:
		switch typ {
		case "DATE":
			return x.Format("2006-01-02")
		case "TIME":
			return x.Format("15:04:05.9999999")
		case "DATETIME", "DATETIME2", "SMALLDATETIME":
			return x.Format("2006-01-02 15:04:05.999999999")
		}
	}
	return normalizeCell(v)
}

// msRowStmt: pernyataan yang menghasilkan result set (dibaca lewat Query, bukan Exec).
func msRowStmt(first string) bool {
	switch first {
	case "SELECT", "WITH", "EXEC", "EXECUTE", "DBCC":
		return true
	}
	return false
}

func (d *msDriver) Query(ctx context.Context, req QueryReq, limit int) (*Result, error) {
	conn, err := d.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if req.Database != "" {
		if _, err := conn.ExecContext(ctx, "USE "+QuoteIdent(KindMSSQL, req.Database)); err != nil {
			return nil, err
		}
	}
	// Konteks database kembali ke bawaan saat koneksi dipakai ulang (reset sesi driver).
	if !msRowStmt(firstWord(req.Text)) {
		r, err := conn.ExecContext(ctx, req.Text)
		if err != nil {
			return nil, err
		}
		n, _ := r.RowsAffected()
		return &Result{Kind: "status", Affected: &n, Message: fmt.Sprintf("OK, %d baris terpengaruh", n)}, nil
	}

	// Konteks anak: pada batas baris, pembatalan mengirim attention sehingga Close tidak
	// perlu menguras sisa hasil.
	qctx, qcancel := context.WithCancel(ctx)
	defer qcancel()
	rows, err := conn.QueryContext(qctx, req.Text)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSQLRows(rows, limit, req.ReadOnly(), qcancel, msCell)
}

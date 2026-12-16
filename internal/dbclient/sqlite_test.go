package dbclient

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newSQLiteFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "uji dengan spasi.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		"CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT NOT NULL, note TEXT, big INTEGER, data BLOB, born DATETIME)",
		"INSERT INTO t VALUES (1,'a',NULL,9223372036854775807,x'dead','2024-05-06 07:08:09'),(2,'b','',2,NULL,NULL)",
		"CREATE VIEW v AS SELECT id FROM t",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestSQLite(t *testing.T) {
	path := newSQLiteFile(t)
	dir := t.TempDir()
	m := NewManager(Open(filepath.Join(dir, "c.json")), OpenHistory(filepath.Join(dir, "h.json")))
	t.Cleanup(m.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if _, err := Normalize(Connection{Name: "x", Kind: KindSQLite}); err == nil {
		t.Error("path wajib untuk SQLite")
	}
	ro := true
	saved, err := m.store.Upsert(Input{Connection: Connection{Name: "lite", Kind: KindSQLite, Database: path}, ReadOnly: &ro})
	if err != nil {
		t.Fatal(err)
	}
	if r := m.Test(ctx, Input{Connection: Connection{ID: saved.ID, Name: "lite", Kind: KindSQLite, Database: path}}); !r.OK || !strings.HasPrefix(r.Info, "SQLite ") {
		t.Fatalf("test: %+v", r)
	}
	if r := m.Test(ctx, Input{Connection: Connection{Name: "x", Kind: KindSQLite, Database: path + ".tidak-ada"}}); r.OK {
		t.Fatal("file yang tidak ada harus gagal (mode tidak boleh membuat file)")
	}
	tabs, err := m.Browse(ctx, saved.ID, BrowseReq{Op: "tables"})
	if err != nil || len(tabs.Items) != 2 || tabs.Items[0].Name != "t" || tabs.Items[1].Kind != "view" {
		t.Fatalf("tables: %+v %v", tabs, err)
	}
	cols, err := m.Browse(ctx, saved.ID, BrowseReq{Op: "columns", Table: "t"})
	if err != nil || len(cols.Items) != 6 || cols.Items[0].Meta["key"] != "PRI" || cols.Items[1].Meta["nullable"] != false {
		t.Fatalf("columns: %+v %v", cols, err)
	}
	res, err := m.Query(ctx, QueryReq{ConnectionID: saved.ID, Text: "SELECT * FROM t ORDER BY id"})
	if err != nil || res.RowCount != 2 || res.Rows[0][2] != nil || res.Rows[1][2] != "" ||
		res.Rows[0][3] != "9223372036854775807" || res.Rows[0][4] != `\xdead` || res.Rows[0][5] != "2024-05-06T07:08:09Z" {
		t.Fatalf("hasil: %+v %v", res, err)
	}
	res, err = m.Query(ctx, QueryReq{ConnectionID: saved.ID, Text: "WITH RECURSIVE c(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM c LIMIT 1000) SELECT n FROM c", Limit: 10})
	if err != nil || res.RowCount != 10 || !res.Truncated {
		t.Fatalf("limit: %+v %v", res, err)
	}
	if _, err := m.Query(ctx, QueryReq{ConnectionID: saved.ID, Text: "DELETE FROM t"}); err == nil {
		t.Fatal("DELETE harus ditolak guard")
	}
	// Lapisan kedua: langsung ke driver, file dibuka mode=ro sehingga SQLite sendiri menolak.
	d, _, release, err := m.acquire(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Query(ctx, QueryReq{Text: "DELETE FROM t", readOnly: true, timeout: 10 * time.Second}, 10)
	release()
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "readonly") {
		t.Fatalf("mode=ro harus menolak tulis: %v", err)
	}

	// Mode tulis, termasuk trigger ber-';' internal.
	rw := false
	wsaved, err := m.store.Upsert(Input{Connection: Connection{Name: "lite-w", Kind: KindSQLite, Database: path}, ReadOnly: &rw})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO t (id, name) VALUES (3,'c')",
		"CREATE TABLE log (msg TEXT)",
		"CREATE TRIGGER trg AFTER INSERT ON t BEGIN INSERT INTO log VALUES ('x'); INSERT INTO log VALUES ('y'); END;",
		"INSERT INTO t (id, name) VALUES (4,'d')",
	} {
		if _, err := m.Query(ctx, QueryReq{ConnectionID: wsaved.ID, Text: q}); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	res, err = m.Query(ctx, QueryReq{ConnectionID: wsaved.ID, Text: "SELECT count(*) FROM log"})
	if err != nil || res.Rows[0][0] != int64(2) {
		t.Fatalf("trigger tidak utuh: %+v %v", res, err)
	}
	if _, err := PrepareSQL(KindSQLite, "SELECT [a;b] FROM t", true); err != nil {
		t.Errorf("kurung siku: %v", err)
	}
}

func TestKindFamilies(t *testing.T) {
	for k, port := range map[Kind]int{KindMariaDB: 3306, KindTiDB: 4000, KindCockroach: 26257} {
		c, err := Normalize(Connection{Name: "x", Kind: k})
		if err != nil || c.Port != port {
			t.Errorf("%s: %+v %v", k, c, err)
		}
		if _, ok := factories[k]; !ok {
			t.Errorf("%s: driver belum terdaftar", k)
		}
	}
	// Dialek mengikuti jenis induk.
	if got := QuoteIdent(KindTiDB, "a`b"); got != "`a``b`" {
		t.Errorf("tidb quote: %s", got)
	}
	if got := QuoteIdent(KindCockroach, `a"b`); got != `"a""b"` {
		t.Errorf("cockroach quote: %s", got)
	}
	if _, err := PrepareSQL(KindMariaDB, "SELECT 1 # komentar; DELETE", true); err != nil {
		t.Errorf("komentar # harus dikenali pada keluarga MySQL: %v", err)
	}
	if _, err := PrepareSQL(KindCockroach, "SELECT $$a;b$$", true); err != nil {
		t.Errorf("dollar-quote pada keluarga PG: %v", err)
	}
}

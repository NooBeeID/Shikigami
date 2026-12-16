//go:build integration

package dbclient

// Uji integrasi SQL Server dan Oracle (belum pernah dijalankan terhadap server sungguhan
// pada saat ditulis; jalankan sebelum mengandalkannya). Format env: host:port:user:password.
//
//	docker run -d --name shikigami-dbtest-mssql -e ACCEPT_EULA=Y -e MSSQL_SA_PASSWORD=$PW -p 127.0.0.1:14339:1433 mcr.microsoft.com/mssql/server:2022-latest
//	docker run -d --name shikigami-dbtest-oracle -e ORACLE_PASSWORD=$PW -p 127.0.0.1:15219:1521 gvenzl/oracle-free:slim
//
//	SHIKIGAMI_DBTEST_MSSQL=127.0.0.1:14339:sa:$PW SHIKIGAMI_DBTEST_ORACLE=127.0.0.1:15219:system:$PW \
//	  go test -tags integration -run 'Integration(MSSQL|Oracle)' ./internal/dbclient
//
// Oracle: service name bawaan image gvenzl adalah FREEPDB1 (isi lewat SHIKIGAMI_DBTEST_ORACLE_SERVICE).

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestIntegrationMSSQL(t *testing.T) {
	c := envConn(t, "SHIKIGAMI_DBTEST_MSSQL", KindMSSQL)
	wm, wid := newMgr(t, c, true)
	ctx := ctxT(t)
	if r := wm.Test(ctx, Input{Connection: Connection{Name: "x", Kind: KindMSSQL, Host: c.Host, Port: c.Port, User: c.User, Password: c.Password}}); !r.OK {
		t.Fatalf("test: %+v", r)
	}
	for _, q := range []string{
		"IF OBJECT_ID('dbo.shikigami_it') IS NOT NULL DROP TABLE dbo.shikigami_it",
		"CREATE TABLE dbo.shikigami_it (id int primary key, name nvarchar(50), note nvarchar(max), g uniqueidentifier, amt decimal(10,2))",
		"INSERT INTO dbo.shikigami_it VALUES (1,N'a',NULL,NEWID(),12.50),(2,N'b',N'',NEWID(),0)",
	} {
		if _, err := wm.Query(ctx, QueryReq{ConnectionID: wid, Database: "master", Text: q}); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	defer wm.Query(ctx, QueryReq{ConnectionID: wid, Database: "master", Text: "DROP TABLE dbo.shikigami_it"})

	rm, rid := newMgr(t, c, false)
	cols, err := rm.Browse(ctx, rid, BrowseReq{Op: "columns", Database: "master", Schema: "dbo", Table: "shikigami_it"})
	if err != nil || len(cols.Items) != 5 || cols.Items[0].Meta["key"] != "PRI" || cols.Items[1].Meta["type"] != "nvarchar(50)" {
		t.Fatalf("columns: %+v %v", cols, err)
	}
	res, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: "master", Text: "SELECT * FROM dbo.shikigami_it ORDER BY id"})
	if err != nil || res.RowCount != 2 || res.Rows[0][2] != nil || res.Rows[1][2] != "" || res.Rows[0][4] != "12.50" {
		t.Fatalf("NULL vs kosong / decimal: %+v %v", res, err)
	}
	if g, _ := res.Rows[0][3].(string); len(g) != 36 {
		t.Fatalf("guid: %v", res.Rows[0][3])
	}
	res, err = rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "SELECT TOP 1000 object_id FROM sys.all_objects", Limit: 10})
	if err != nil || res.RowCount != 10 || !res.Truncated {
		t.Fatalf("limit: %+v %v", res, err)
	}
	if _, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "DELETE FROM dbo.shikigami_it"}); err == nil {
		t.Fatal("DELETE harus ditolak guard")
	}
	// Konteks database tidak boleh bocor ke query berikutnya lewat pool.
	if r, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: "tempdb", Text: "SELECT DB_NAME()"}); err != nil || r.Rows[0][0] != "tempdb" {
		t.Fatalf("USE: %+v %v", r, err)
	}
	if r, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "SELECT DB_NAME()"}); err != nil || r.Rows[0][0] == "tempdb" {
		t.Fatalf("konteks database bocor: %+v %v", r, err)
	}
	err, took := cancelAfter(t, wm, QueryReq{ConnectionID: wid, Text: "WAITFOR DELAY '00:01:00'"})
	if err == nil || !strings.Contains(err.Error(), "dibatalkan") || took > 8*time.Second {
		t.Fatalf("cancel: %v (%v)", err, took)
	}
}

func TestIntegrationOracle(t *testing.T) {
	c := envConn(t, "SHIKIGAMI_DBTEST_ORACLE", KindOracle)
	c.Database = os.Getenv("SHIKIGAMI_DBTEST_ORACLE_SERVICE")
	if c.Database == "" {
		c.Database = "FREEPDB1"
	}
	wm, wid := newMgr(t, c, true)
	ctx := ctxT(t)
	if r := wm.Test(ctx, Input{Connection: c}); !r.OK {
		t.Fatalf("test: %+v", r)
	}
	_, _ = wm.Query(ctx, QueryReq{ConnectionID: wid, Text: "DROP TABLE shikigami_it"}) // abaikan bila belum ada
	for _, q := range []string{
		"CREATE TABLE shikigami_it (id NUMBER(10) PRIMARY KEY, name VARCHAR2(50), note VARCHAR2(100), amt NUMBER(10,2), d DATE)",
		"INSERT INTO shikigami_it VALUES (1,'a',NULL,12.5,DATE '2024-05-06')",
		"INSERT INTO shikigami_it VALUES (2,'b','',0,NULL)",
		"BEGIN\n  UPDATE shikigami_it SET name = 'bb' WHERE id = 2;\n  COMMIT;\nEND;",
	} {
		if _, err := wm.Query(ctx, QueryReq{ConnectionID: wid, Text: q}); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	defer wm.Query(ctx, QueryReq{ConnectionID: wid, Text: "DROP TABLE shikigami_it"})
	// Transaksi read-only memakai snapshot SCN; tabel yang baru dibuat/diubah DDL kurang dari
	// ~1 detik lalu memberi ORA-01466. Beri jeda agar test tidak bergantung pada kebetulan waktu.
	time.Sleep(3 * time.Second)

	rm, rid := newMgr(t, c, false)
	owner := strings.ToUpper(c.User)
	cols, err := rm.Browse(ctx, rid, BrowseReq{Op: "columns", Schema: owner, Table: "SHIKIGAMI_IT"})
	if err != nil || len(cols.Items) != 5 || cols.Items[0].Meta["key"] != "PRI" || cols.Items[1].Meta["type"] != "VARCHAR2(50)" {
		t.Fatalf("columns: %+v %v", cols, err)
	}
	res, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "SELECT * FROM shikigami_it ORDER BY id"})
	if err != nil || res.RowCount != 2 || res.Rows[0][2] != nil || res.Rows[1][1] != "bb" || res.Rows[0][4] != "2024-05-06 00:00:00" {
		t.Fatalf("hasil: %+v %v", res, err)
	}
	res, err = rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "SELECT level FROM dual CONNECT BY level <= 100", Limit: 10})
	if err != nil || res.RowCount != 10 || !res.Truncated {
		t.Fatalf("limit: %+v %v", res, err)
	}
	if _, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "DELETE FROM shikigami_it"}); err == nil {
		t.Fatal("DELETE harus ditolak guard")
	}
	// Lapisan kedua: SELECT ... FOR UPDATE lolos allowlist tetapi ditolak transaksi read-only (ORA-01456).
	if _, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "SELECT * FROM shikigami_it FOR UPDATE"}); err == nil {
		t.Fatal("transaksi read-only harus menolak FOR UPDATE")
	}
	err, took := cancelAfter(t, rm, QueryReq{ConnectionID: rid, Text: "SELECT COUNT(*) FROM all_objects a, all_objects b, all_objects c"})
	if err == nil || !strings.Contains(err.Error(), "dibatalkan") || took > 10*time.Second {
		t.Fatalf("cancel: %v (%v)", err, took)
	}
}

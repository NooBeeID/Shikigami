//go:build integration

package dbclient

// Keluarga MySQL/PG. Container sementara:
//
//	docker run -d --name shikigami-dbtest-maria -e MARIADB_ROOT_PASSWORD=$PW -p 127.0.0.1:33079:3306 mariadb:11
//	docker run -d --name shikigami-dbtest-tidb  -p 127.0.0.1:40009:4000 pingcap/tidb:latest
//	docker run -d --name shikigami-dbtest-crdb  -p 127.0.0.1:26259:26257 cockroachdb/cockroach:latest start-single-node --insecure
//
//	SHIKIGAMI_DBTEST_MARIADB=127.0.0.1:33079:root:$PW SHIKIGAMI_DBTEST_TIDB=127.0.0.1:40009:root: \
//	SHIKIGAMI_DBTEST_CRDB=127.0.0.1:26259:root: go test -tags integration -run IntegrationFamily ./internal/dbclient

import (
	"strings"
	"testing"
	"time"
)

func familyTest(t *testing.T, env string, k Kind, infoPrefix, sleepSQL string, setup []string, table, schema string) {
	c := envConn(t, env, k)
	wm, wid := newMgr(t, c, true)
	ctx := ctxT(t)
	r := wm.Test(ctx, Input{Connection: Connection{Name: "x", Kind: k, Host: c.Host, Port: c.Port, User: c.User, Password: c.Password}})
	if !r.OK || !strings.HasPrefix(r.Info, infoPrefix) {
		t.Fatalf("test: %+v (info harus berawalan %q)", r, infoPrefix)
	}
	for _, q := range setup {
		if _, err := wm.Query(ctx, QueryReq{ConnectionID: wid, Text: q}); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	rm, rid := newMgr(t, c, false)
	dbs, err := rm.Browse(ctx, rid, BrowseReq{Op: "databases"})
	if err != nil || len(dbs.Items) == 0 {
		t.Fatalf("databases: %+v %v", dbs, err)
	}
	cols, err := rm.Browse(ctx, rid, BrowseReq{Op: "columns", Database: schema, Schema: "public", Table: "t"})
	if err != nil || len(cols.Items) != 3 || cols.Items[0].Meta["key"] != "PRI" {
		t.Fatalf("columns: %+v %v", cols, err)
	}
	tabs, err := rm.Browse(ctx, rid, BrowseReq{Op: "tables", Database: schema, Schema: "public"})
	if err != nil {
		t.Fatalf("tables: %v", err)
	}
	found := false
	for _, it := range tabs.Items {
		found = found || it.Name == "t"
	}
	if !found {
		t.Fatalf("tabel t tidak muncul: %+v", tabs)
	}
	res, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: schema, Text: table})
	if err != nil || res.RowCount != 2 || res.Rows[0][2] != nil || res.Rows[1][2] != "" {
		t.Fatalf("NULL vs kosong: %+v %v", res, err)
	}
	if _, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: schema, Text: "DELETE FROM t"}); err == nil {
		t.Fatal("DELETE harus ditolak guard")
	}
	err, took := cancelAfter(t, rm, QueryReq{ConnectionID: rid, Text: sleepSQL})
	if err == nil || !strings.Contains(err.Error(), "dibatalkan") || took > 8*time.Second {
		t.Fatalf("cancel: %v (%v)", err, took)
	}
}

func mysqlFamilySetup() []string {
	return []string{
		"CREATE DATABASE IF NOT EXISTS shikigami_it",
		"DROP TABLE IF EXISTS shikigami_it.t",
		"CREATE TABLE shikigami_it.t (id int primary key, name varchar(20), note varchar(20))",
		"INSERT INTO shikigami_it.t VALUES (1,'a',NULL),(2,'b','')",
	}
}

func TestIntegrationFamilyMariaDB(t *testing.T) {
	familyTest(t, "SHIKIGAMI_DBTEST_MARIADB", KindMariaDB, "MariaDB ", "SELECT SLEEP(60)", mysqlFamilySetup(), "SELECT * FROM t ORDER BY id", "shikigami_it")
}

func TestIntegrationFamilyTiDB(t *testing.T) {
	familyTest(t, "SHIKIGAMI_DBTEST_TIDB", KindTiDB, "TiDB ", "SELECT SLEEP(60)", mysqlFamilySetup(), "SELECT * FROM t ORDER BY id", "shikigami_it")
}

func TestIntegrationFamilyCockroach(t *testing.T) {
	familyTest(t, "SHIKIGAMI_DBTEST_CRDB", KindCockroach, "CockroachDB", "SELECT pg_sleep(60)", []string{
		"DROP TABLE IF EXISTS t",
		"CREATE TABLE t (id int primary key, name text, note text)",
		"INSERT INTO t VALUES (1,'a',NULL),(2,'b','')",
	}, "SELECT * FROM t ORDER BY id", "")
}

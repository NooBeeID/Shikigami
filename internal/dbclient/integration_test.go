//go:build integration

package dbclient

// Uji integrasi terhadap server database sungguhan. Tidak jalan secara bawaan.
//
// Jalankan, mis. dengan container sementara (nama berawalan shikigami-dbtest-, port non-standar):
//
//	docker run -d --name shikigami-dbtest-pg    -e POSTGRES_PASSWORD=$PW -p 127.0.0.1:54329:5432 postgres:16-alpine
//	docker run -d --name shikigami-dbtest-mysql -e MYSQL_ROOT_PASSWORD=$PW -p 127.0.0.1:33069:3306 mysql:8
//	docker run -d --name shikigami-dbtest-mongo -e MONGO_INITDB_ROOT_USERNAME=root -e MONGO_INITDB_ROOT_PASSWORD=$PW -p 127.0.0.1:27029:27017 mongo:7
//	docker run -d --name shikigami-dbtest-redis -p 127.0.0.1:63799:6379 redis:7-alpine redis-server --requirepass $PW
//
//	SHIKIGAMI_DBTEST_PG=127.0.0.1:54329:postgres:$PW SHIKIGAMI_DBTEST_MYSQL=127.0.0.1:33069:root:$PW \
//	SHIKIGAMI_DBTEST_MONGO=127.0.0.1:27029:root:$PW SHIKIGAMI_DBTEST_REDIS=127.0.0.1:63799::$PW \
//	  go test -tags integration -run Integration ./internal/dbclient
//
// Format env: host:port:user:password. Hapus container setelah selesai (docker rm -f).

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func envConn(t *testing.T, key string, kind Kind) Connection {
	t.Helper()
	v := os.Getenv(key)
	if v == "" {
		t.Skipf("%s tidak diatur", key)
	}
	p := strings.SplitN(v, ":", 4)
	if len(p) != 4 {
		t.Fatalf("%s harus host:port:user:password", key)
	}
	port, _ := strconv.Atoi(p[1])
	return Connection{Name: "it-" + string(kind), Kind: kind, Host: p[0], Port: port, User: p[2], Password: p[3]}
}

func newMgr(t *testing.T, c Connection, writable bool) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	m := NewManager(Open(filepath.Join(dir, "c.json")), OpenHistory(filepath.Join(dir, "h.json")))
	t.Cleanup(m.Close)
	ro := !writable
	saved, err := m.store.Upsert(Input{Connection: c, ReadOnly: &ro})
	if err != nil {
		t.Fatal(err)
	}
	return m, saved.ID
}

func ctxT(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// cancelAfter menjalankan q di goroutine, membatalkan setelah 700 ms, dan mengembalikan galat serta lama.
func cancelAfter(t *testing.T, m *Manager, req QueryReq) (error, time.Duration) {
	t.Helper()
	req.QueryID = "it-cancel-" + req.ConnectionID
	done := make(chan error, 1)
	start := time.Now()
	go func() { _, err := m.Query(context.Background(), req); done <- err }()
	time.Sleep(700 * time.Millisecond)
	if !m.Cancel(req.QueryID) {
		t.Fatal("query tidak ditemukan untuk dibatalkan")
	}
	select {
	case err := <-done:
		return err, time.Since(start)
	case <-time.After(15 * time.Second):
		t.Fatal("pembatalan tidak mengembalikan query")
	}
	return nil, 0
}

func TestIntegrationPostgres(t *testing.T) {
	c := envConn(t, "SHIKIGAMI_DBTEST_PG", KindPostgres)
	wm, wid := newMgr(t, c, true)
	ctx := ctxT(t)
	if r := wm.Test(ctx, Input{Connection: Connection{Name: "x", Kind: KindPostgres, Host: c.Host, Port: c.Port, User: c.User, Password: c.Password}}); !r.OK {
		t.Fatalf("test: %+v", r)
	}
	for _, q := range []string{
		"DROP TABLE IF EXISTS shikigami_it",
		"CREATE TABLE shikigami_it (id int primary key, name text, note text)",
		"INSERT INTO shikigami_it VALUES (1,'a',NULL),(2,'b','')",
	} {
		if _, err := wm.Query(ctx, QueryReq{ConnectionID: wid, Text: q}); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	defer wm.Query(ctx, QueryReq{ConnectionID: wid, Text: "DROP TABLE IF EXISTS shikigami_it"})

	rm, rid := newMgr(t, c, false)
	cols, err := rm.Browse(ctx, rid, BrowseReq{Op: "columns", Schema: "public", Table: "shikigami_it"})
	if err != nil || len(cols.Items) != 3 || cols.Items[0].Meta["key"] != "PRI" {
		t.Fatalf("columns: %+v %v", cols, err)
	}
	res, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "SELECT * FROM shikigami_it ORDER BY id"})
	if err != nil || res.RowCount != 2 || res.Rows[0][2] != nil || res.Rows[1][2] != "" {
		t.Fatalf("NULL vs kosong: %+v %v", res, err)
	}
	res, err = rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "SELECT generate_series(1,100)", Limit: 10})
	if err != nil || res.RowCount != 10 || !res.Truncated {
		t.Fatalf("limit: %+v %v", res, err)
	}
	if _, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "DELETE FROM shikigami_it"}); err == nil {
		t.Fatal("DELETE harus ditolak guard")
	}
	// Lapisan kedua: lolos allowlist (WITH) tetapi harus ditolak transaksi read-only di server.
	if _, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Text: "WITH x AS (DELETE FROM shikigami_it RETURNING 1) SELECT * FROM x"}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "read-only") {
		t.Fatalf("tx read-only harus menolak: %v", err)
	}
	err, took := cancelAfter(t, rm, QueryReq{ConnectionID: rid, Text: "SELECT pg_sleep(60)"})
	if err == nil || !strings.Contains(err.Error(), "dibatalkan") || took > 8*time.Second {
		t.Fatalf("cancel: %v (%v)", err, took)
	}
	time.Sleep(500 * time.Millisecond)
	act, err := wm.Query(ctx, QueryReq{ConnectionID: wid, Text: "SELECT count(*) FROM pg_stat_activity WHERE state = 'active' AND query LIKE '%pg_sleep(60)%' AND pid <> pg_backend_pid()"})
	if err != nil || act.Rows[0][0] != int64(0) {
		t.Fatalf("query masih aktif di server: %+v %v", act, err)
	}
}

func TestIntegrationMySQL(t *testing.T) {
	c := envConn(t, "SHIKIGAMI_DBTEST_MYSQL", KindMySQL)
	wm, wid := newMgr(t, c, true)
	ctx := ctxT(t)
	if r := wm.Test(ctx, Input{Connection: Connection{Name: "x", Kind: KindMySQL, Host: c.Host, Port: c.Port, User: c.User, Password: c.Password}}); !r.OK {
		t.Fatalf("test: %+v", r)
	}
	for _, q := range []string{
		"CREATE DATABASE IF NOT EXISTS shikigami_it",
		"DROP TABLE IF EXISTS shikigami_it.t",
		"CREATE TABLE shikigami_it.t (id int primary key, name varchar(20), note varchar(20))",
		"INSERT INTO shikigami_it.t VALUES (1,'a',NULL),(2,'b','')",
	} {
		if _, err := wm.Query(ctx, QueryReq{ConnectionID: wid, Text: q}); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	defer wm.Query(ctx, QueryReq{ConnectionID: wid, Text: "DROP DATABASE IF EXISTS shikigami_it"})

	rm, rid := newMgr(t, c, false)
	cols, err := rm.Browse(ctx, rid, BrowseReq{Op: "columns", Database: "shikigami_it", Table: "t"})
	if err != nil || len(cols.Items) != 3 || cols.Items[0].Meta["key"] != "PRI" {
		t.Fatalf("columns: %+v %v", cols, err)
	}
	res, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: "shikigami_it", Text: "SELECT * FROM t ORDER BY id"})
	if err != nil || res.RowCount != 2 || res.Rows[0][2] != nil || res.Rows[1][2] != "" {
		t.Fatalf("NULL vs kosong: %+v %v", res, err)
	}
	if _, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: "shikigami_it", Text: "DELETE FROM t"}); err == nil {
		t.Fatal("DELETE harus ditolak guard")
	}
	// Lapisan kedua: lewati PrepareSQL, langsung ke driver dalam START TRANSACTION READ ONLY.
	d, _, release, err := rm.acquire(rid)
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Query(ctx, QueryReq{Database: "shikigami_it", Text: "DELETE FROM t", readOnly: true, timeout: 10 * time.Second}, 10)
	release()
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "read only") {
		t.Fatalf("tx read-only harus menolak: %v", err)
	}
	err, took := cancelAfter(t, rm, QueryReq{ConnectionID: rid, Text: "SELECT SLEEP(60)"})
	if err == nil || !strings.Contains(err.Error(), "dibatalkan") || took > 8*time.Second {
		t.Fatalf("cancel: %v (%v)", err, took)
	}
	time.Sleep(500 * time.Millisecond)
	act, err := wm.Query(ctx, QueryReq{ConnectionID: wid, Text: "SELECT COUNT(*) FROM information_schema.processlist WHERE info LIKE '%SLEEP(60)%' AND id <> CONNECTION_ID()"})
	if err != nil || act.Rows[0][0] != int64(0) {
		t.Fatalf("query masih aktif di server: %+v %v", act, err)
	}
}

func TestIntegrationRedis(t *testing.T) {
	c := envConn(t, "SHIKIGAMI_DBTEST_REDIS", KindRedis)
	ctx := ctxT(t)
	raw := redis.NewClient(&redis.Options{Addr: c.Host + ":" + strconv.Itoa(c.Port), Username: c.User, Password: c.Password, DB: 3})
	defer raw.Close()
	raw.FlushDB(ctx)
	raw.Set(ctx, "it:str", "halo", 0)
	raw.HSet(ctx, "it:hash", "a", "1", "b", "2")
	raw.RPush(ctx, "it:list", "x", "y")
	raw.SAdd(ctx, "it:set", "m")
	raw.ZAdd(ctx, "it:z", redis.Z{Score: 1.5, Member: "z1"})
	raw.XAdd(ctx, &redis.XAddArgs{Stream: "it:s", Values: map[string]any{"f": "v"}})
	raw.Expire(ctx, "it:str", time.Hour)
	defer raw.FlushDB(context.Background())

	rm, rid := newMgr(t, c, false)
	ks, err := rm.Browse(ctx, rid, BrowseReq{Op: "keys", Database: "3", Pattern: "it:*"})
	if err != nil || len(ks.Items) != 6 {
		t.Fatalf("keys: %+v %v", ks, err)
	}
	for _, it := range ks.Items {
		v, err := rm.Browse(ctx, rid, BrowseReq{Op: "value", Database: "3", Table: it.Name})
		if err != nil || v.Items[0].Meta["value"] == nil {
			t.Fatalf("value %s: %+v %v", it.Name, v, err)
		}
	}
	res, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: "3", Text: "GET it:str\nHGETALL it:hash"})
	if err != nil || res.RowCount != 2 {
		t.Fatalf("console: %+v %v", res, err)
	}
	for _, bad := range []string{"SET a b", "DEL it:str", "FLUSHDB", "CONFIG SET maxmemory 1"} {
		if _, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: "3", Text: bad}); err == nil {
			t.Fatalf("%q harus ditolak", bad)
		}
	}
	if raw.Exists(ctx, "it:str").Val() != 1 {
		t.Fatal("key terhapus padahal read-only")
	}
	wm, wid := newMgr(t, c, true)
	if _, err := wm.Query(ctx, QueryReq{ConnectionID: wid, Database: "3", Text: "SET it:new 1"}); err != nil {
		t.Fatalf("mode tulis: %v", err)
	}
	err, took := cancelAfter(t, wm, QueryReq{ConnectionID: wid, Database: "3", Text: "BLPOP it:never 60"})
	if err == nil || took > 8*time.Second {
		t.Fatalf("cancel: %v (%v)", err, took)
	}
}

func TestIntegrationMongo(t *testing.T) {
	c := envConn(t, "SHIKIGAMI_DBTEST_MONGO", KindMongo)
	ctx := ctxT(t)
	raw, err := mongo.Connect(options.Client().SetHosts([]string{c.Host + ":" + strconv.Itoa(c.Port)}).SetDirect(true).
		SetAuth(options.Credential{Username: c.User, Password: c.Password, AuthSource: "admin"}))
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Disconnect(context.Background())
	coll := raw.Database("shikigami_it").Collection("c")
	_ = coll.Drop(ctx)
	if _, err := coll.InsertMany(ctx, []any{bson.D{{Key: "n", Value: 1}}, bson.D{{Key: "n", Value: 2}}, bson.D{{Key: "n", Value: 3}}}); err != nil {
		t.Fatal(err)
	}
	defer raw.Database("shikigami_it").Drop(context.Background())

	rm, rid := newMgr(t, c, false)
	cs, err := rm.Browse(ctx, rid, BrowseReq{Op: "collections", Database: "shikigami_it"})
	if err != nil || len(cs.Items) != 1 || cs.Items[0].Meta["estCount"] != int64(3) {
		t.Fatalf("collections: %+v %v", cs, err)
	}
	res, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: "shikigami_it", Mongo: &MongoQuery{Collection: "c", Filter: `{"n": {"$gte": 2}}`, Sort: `{"n": -1}`}})
	if err != nil || res.RowCount != 2 || !strings.Contains(string(res.Docs[0]), `"n": 3`) && !strings.Contains(string(res.Docs[0]), `"n":3`) {
		t.Fatalf("find: %+v %v", res, err)
	}
	res, err = rm.Query(ctx, QueryReq{ConnectionID: rid, Database: "shikigami_it", Limit: 2, Mongo: &MongoQuery{Collection: "c", Mode: "aggregate", Pipeline: `[{"$sort": {"n": 1}}]`}})
	if err != nil || res.RowCount != 2 || !res.Truncated {
		t.Fatalf("aggregate/limit: %+v %v", res, err)
	}
	for _, p := range []string{`[{"$out": "x"}]`, `[{"$match": {"$where": "1"}}]`} {
		if _, err := rm.Query(ctx, QueryReq{ConnectionID: rid, Database: "shikigami_it", Mongo: &MongoQuery{Collection: "c", Mode: "aggregate", Pipeline: p}}); err == nil {
			t.Fatalf("%s harus ditolak di read-only", p)
		}
	}
	wm, wid := newMgr(t, c, true)
	err, took := cancelAfter(t, wm, QueryReq{ConnectionID: wid, Database: "shikigami_it", Mongo: &MongoQuery{Collection: "c", Filter: `{"$where": "sleep(60000) || true"}`}})
	if err == nil || took > 10*time.Second {
		t.Fatalf("cancel: %v (%v)", err, took)
	}
}

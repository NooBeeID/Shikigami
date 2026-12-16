package dbclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPrepareSQLReadOnly(t *testing.T) {
	ok := []string{
		"SELECT 1",
		"  select * from t; ",
		"-- komentar\nSELECT 1",
		"/* x */ WITH a AS (SELECT 1) SELECT * FROM a",
		"(SELECT 1) UNION (SELECT 2)",
		"SHOW TABLES",
		"EXPLAIN SELECT 1",
		"select ';' as semi, 'a--b' as c",
		"SELECT $$ a; b $$",
		`SELECT "x;y" FROM t`,
	}
	for _, q := range ok {
		if _, err := PrepareSQL(KindPostgres, q, true); err != nil {
			t.Errorf("%q harus lolos: %v", q, err)
		}
	}
	bad := []string{
		"INSERT INTO t VALUES (1)",
		"update t set a=1",
		"DELETE FROM t",
		"DROP TABLE t",
		"-- SELECT\nDROP TABLE t",
		"/* SELECT */ TRUNCATE t",
		"SELECT 1; DROP TABLE t",
		"COMMIT",
		"SET TRANSACTION READ WRITE",
		"BEGIN",
		"CALL p()",
		"",
		"   ; ",
	}
	for _, q := range bad {
		if _, err := PrepareSQL(KindPostgres, q, true); err == nil {
			t.Errorf("%q harus ditolak", q)
		}
	}
	if _, err := PrepareSQL(KindMySQL, "SELECT * FROM t INTO OUTFILE '/tmp/x'", true); err == nil {
		t.Error("INTO OUTFILE harus ditolak")
	}
	// komentar # hanya MySQL
	if _, err := PrepareSQL(KindMySQL, "# hai\nSELECT 1", true); err != nil {
		t.Errorf("komentar # MySQL: %v", err)
	}
	if _, err := PrepareSQL(KindMySQL, `SELECT 'a\'; DROP x'`, true); err != nil {
		t.Errorf("escape backslash MySQL: %v", err)
	}
	// mode tulis tetap satu pernyataan
	if _, err := PrepareSQL(KindPostgres, "INSERT INTO t VALUES (1)", false); err != nil {
		t.Errorf("mode tulis: %v", err)
	}
	if _, err := PrepareSQL(KindPostgres, "INSERT INTO t VALUES (1); DELETE FROM t", false); err == nil {
		t.Error("multi-pernyataan harus ditolak walau mode tulis")
	}
}

func TestScrub(t *testing.T) {
	c := Connection{Password: "s3cretPW", URI: "mongodb://bob:uriPass99@h:27017/db"}
	cases := []string{
		"gagal: password s3cretPW salah",
		"dial mongodb://bob:uriPass99@h:27017/db gagal",
		"postgres://u:xyz789@host/db: timeout",
	}
	for _, m := range cases {
		out := Scrub(m, c)
		for _, leak := range []string{"s3cretPW", "uriPass99", "xyz789"} {
			if strings.Contains(out, leak) {
				t.Errorf("bocor %q di %q", leak, out)
			}
		}
	}
	if got := maskURI("redis://:pw@h:6379/0"); strings.Contains(got, "pw@") || !strings.Contains(got, masked) {
		t.Errorf("maskURI: %s", got)
	}
}

func TestViewHidesSecrets(t *testing.T) {
	c := Connection{ID: "a", Name: "x", Kind: KindMongo, Password: "topsecret", URI: "mongodb://u:topsecret@h/db"}
	b, _ := json.Marshal(c.ToView())
	if strings.Contains(string(b), "topsecret") {
		t.Fatalf("view membocorkan rahasia: %s", b)
	}
	v := c.ToView()
	if !v.HasPassword || !v.HasURI || !v.ReadOnly {
		t.Fatalf("view: %+v", v)
	}
}

func TestNormalize(t *testing.T) {
	if _, err := Normalize(Connection{Kind: KindPostgres}); err == nil {
		t.Error("nama kosong harus ditolak")
	}
	if _, err := Normalize(Connection{Name: "x", Kind: "cassandra"}); err == nil {
		t.Error("jenis asing harus ditolak")
	}
	if _, err := Normalize(Connection{Name: "x", Kind: KindMySQL, URI: "mysql://x"}); err == nil {
		t.Error("URI untuk mysql harus ditolak")
	}
	if _, err := Normalize(Connection{Name: "x", Kind: KindRedis, URI: "http://x"}); err == nil {
		t.Error("skema URI salah harus ditolak")
	}
	if _, err := Normalize(Connection{Name: "x", Kind: KindRedis, Database: "abc"}); err == nil {
		t.Error("db redis non-angka harus ditolak")
	}
	c, err := Normalize(Connection{Name: " x ", Kind: KindPostgres})
	if err != nil || c.Host != "localhost" || c.Port != 5432 || c.ID == "" || c.Name != "x" {
		t.Fatalf("c=%+v err=%v", c, err)
	}
}

func TestStoreCRUDAndSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dbconnections.json")
	s := Open(path)
	c, err := s.Upsert(Input{Connection: Connection{Name: "pg", Kind: KindPostgres, Host: "h", User: "u", Password: "pw123456"}})
	if err != nil || c.AllowWrite {
		t.Fatalf("baru harus read-only: %+v %v", c, err)
	}
	// edit tanpa password mempertahankan yang lama
	c2, err := s.Upsert(Input{Connection: Connection{ID: c.ID, Name: "pg2", Kind: KindPostgres, Host: "h2", User: "u"}})
	if err != nil || c2.Password != "pw123456" || c2.Name != "pg2" || c2.AllowWrite {
		t.Fatalf("edit: %+v %v", c2, err)
	}
	// read-only dimatikan eksplisit
	f := false
	c3, _ := s.Upsert(Input{Connection: Connection{ID: c.ID, Name: "pg2", Kind: KindPostgres, Host: "h2"}, ReadOnly: &f})
	if !c3.AllowWrite {
		t.Fatal("readOnly=false harus mematikan read-only")
	}
	// hapus password eksplisit
	c4, _ := s.Upsert(Input{Connection: Connection{ID: c.ID, Name: "pg2", Kind: KindPostgres, Host: "h2"}, ClearPassword: true})
	if c4.Password != "" || !c4.AllowWrite {
		t.Fatalf("clear: %+v", c4)
	}
	if _, err := s.Upsert(Input{Connection: Connection{ID: "nope", Name: "x", Kind: KindPostgres}}); err != ErrNotFound {
		t.Fatalf("id asing: %v", err)
	}
	if _, err := s.Upsert(Input{Connection: Connection{ID: c.ID, Name: "x", Kind: KindMySQL}}); err == nil {
		t.Fatal("ubah jenis harus ditolak")
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("izin berkas: %v %v", st, err)
		}
	}
	if err := s.Delete(c.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(c.ID); err != ErrNotFound {
		t.Fatalf("hapus ganda: %v", err)
	}
	// berkas rusak dicadangkan
	os.WriteFile(path, []byte("{rusak"), 0o600)
	l, err := s.List()
	if err != nil || len(l) != 0 {
		t.Fatalf("rusak: %v %v", l, err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("cadangan tidak dibuat")
	}
}

func TestHistory(t *testing.T) {
	h := OpenHistory(filepath.Join(t.TempDir(), "h.json"))
	for i := 0; i < MaxHistory+20; i++ {
		_ = h.Add("c1", HistoryEntry{Text: "q" + string(rune('a'+i%26)) + string(rune('a'+i/26)), OK: true})
	}
	_ = h.Add("c1", HistoryEntry{Text: "dup"})
	_ = h.Add("c1", HistoryEntry{Text: "dup"})
	l := h.List("c1")
	if len(l) != MaxHistory || l[0].Text != "dup" || l[1].Text == "dup" {
		t.Fatalf("len=%d first=%q", len(l), l[0].Text)
	}
	_ = h.Clear("c1")
	if len(h.List("c1")) != 0 {
		t.Fatal("clear")
	}
}

func TestClipAndCells(t *testing.T) {
	s, cut := clipString(strings.Repeat("é", MaxCellBytes), MaxCellBytes)
	if !cut || !strings.HasSuffix(s, TruncMarker) {
		t.Fatal("harus terpotong")
	}
	if !json.Valid([]byte(`"` + strings.ReplaceAll(s, `"`, "") + `"`)) {
		t.Fatal("hasil potong harus UTF-8 valid")
	}
	if normalizeCell(nil) != nil {
		t.Fatal("NULL harus tetap nil")
	}
	if normalizeCell("") != "" {
		t.Fatal("string kosong harus tetap string kosong")
	}
	if v := normalizeCell(int64(1) << 60); v != "1152921504606846976" {
		t.Fatalf("int besar: %v", v)
	}
	if v := normalizeCell([]byte{0xff, 0x00}); v != `\xff00` {
		t.Fatalf("biner: %v", v)
	}
	b := newBudget()
	b.take(MaxResultBytes)
	if !b.exhausted() {
		t.Fatal("anggaran")
	}
}

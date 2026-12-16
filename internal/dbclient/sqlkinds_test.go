package dbclient

import (
	"strings"
	"testing"
	"time"
)

func TestNormalizeNewKinds(t *testing.T) {
	for _, tc := range []struct {
		k    Kind
		port int
	}{{KindMSSQL, 1433}, {KindOracle, 1521}} {
		c, err := Normalize(Connection{Name: "x", Kind: tc.k})
		if err != nil {
			t.Fatalf("%s: %v", tc.k, err)
		}
		if c.Port != tc.port || c.Host != "localhost" {
			t.Errorf("%s: port/host bawaan salah: %d %s", tc.k, c.Port, c.Host)
		}
	}
	if _, err := Normalize(Connection{Name: "x", Kind: KindOracle, URI: "oracle://u:p@h/s"}); err == nil {
		t.Error("URI mentah tidak boleh untuk Oracle")
	}
}

func TestMSSQLReadOnlyGuard(t *testing.T) {
	ok := []string{
		"SELECT * FROM [dbo].[users]",
		"select top 10 name from sys.tables;",
		"WITH c AS (SELECT 1 AS n) SELECT n FROM c",
		"SELECT 'delete me' AS note, [update] FROM t", // kata di string/identifier berkurung bukan perintah
		"SELECT updated_at FROM t WITH (NOLOCK)",
	}
	for _, q := range ok {
		if _, err := PrepareSQL(KindMSSQL, q, true); err != nil {
			t.Errorf("%q harus lolos: %v", q, err)
		}
	}
	bad := []string{
		"DELETE FROM t",
		"EXEC xp_cmdshell 'dir'",
		"SELECT * INTO copy FROM t",
		"WITH c AS (SELECT 1 a) DELETE FROM t",
		"SELECT * FROM OPENROWSET('SQLNCLI','','SELECT 1')",
		"SELECT 1; DROP TABLE t",
		"",
	}
	for _, q := range bad {
		if _, err := PrepareSQL(KindMSSQL, q, true); err == nil {
			t.Errorf("%q harus ditolak", q)
		}
	}
	// Mode tulis: INSERT lolos, dua pernyataan tetap ditolak.
	if _, err := PrepareSQL(KindMSSQL, "INSERT INTO t VALUES (1)", false); err != nil {
		t.Error(err)
	}
	if _, err := PrepareSQL(KindMSSQL, "SELECT 1; SELECT 2", false); err == nil {
		t.Error("dua pernyataan harus ditolak")
	}
}

func TestMSSQLSplitBracket(t *testing.T) {
	// ';' di dalam [ ] bukan pemisah.
	got, err := PrepareSQL(KindMSSQL, "SELECT [a;b] FROM t", true)
	if err != nil || got != "SELECT [a;b] FROM t" {
		t.Errorf("got %q err %v", got, err)
	}
	if QuoteIdent(KindMSSQL, "a]b") != "[a]]b]" {
		t.Error("quote ident mssql")
	}
}

func TestOracleGuard(t *testing.T) {
	ok := []string{
		"SELECT * FROM dual;",
		"select q'[it's; fine]' from dual",
		"WITH x AS (SELECT 1 n FROM dual) SELECT n FROM x",
		`SELECT "UPDATE" FROM t`,
	}
	for _, q := range ok {
		if _, err := PrepareSQL(KindOracle, q, true); err != nil {
			t.Errorf("%q harus lolos: %v", q, err)
		}
	}
	got, _ := PrepareSQL(KindOracle, "SELECT 1 FROM dual;", true)
	if strings.HasSuffix(got, ";") {
		t.Errorf("';' penutup harus dibuang (ORA-00911): %q", got)
	}
	for _, q := range []string{"DELETE FROM t", "EXPLAIN PLAN FOR SELECT 1 FROM dual", "BEGIN NULL; END;", "SELECT 1 FROM dual; SELECT 2 FROM dual"} {
		if _, err := PrepareSQL(KindOracle, q, true); err == nil {
			t.Errorf("%q harus ditolak pada read-only", q)
		}
	}
	// Mode tulis: blok PL/SQL utuh dengan ';' internal dan '/' penutup.
	blk := "-- komentar\nBEGIN\n  INSERT INTO t VALUES (1);\n  COMMIT;\nEND;\n/"
	got, err := PrepareSQL(KindOracle, blk, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "BEGIN") || !strings.HasSuffix(got, "END;") {
		t.Errorf("blok PL/SQL tidak utuh: %q", got)
	}
	if _, err := PrepareSQL(KindOracle, "CREATE OR REPLACE PROCEDURE p AS BEGIN NULL; END;", false); err != nil {
		t.Error(err)
	}
	// CREATE TABLE biasa tetap lewat jalur satu pernyataan.
	if got, _ := PrepareSQL(KindOracle, "CREATE TABLE t (a NUMBER);", false); got != "CREATE TABLE t (a NUMBER)" {
		t.Errorf("got %q", got)
	}
}

func TestSQLCellConversions(t *testing.T) {
	if v := msCell("UNIQUEIDENTIFIER", []byte{0x78, 0x56, 0x34, 0x12, 0x34, 0x12, 0x78, 0x56, 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0}); !strings.EqualFold(v.(string), "12345678-1234-5678-1234-56789abcdef0") {
		t.Errorf("guid: %v", v)
	}
	if v := msCell("VARBINARY", []byte("abc")); v != `\x616263` {
		t.Errorf("binary: %v", v)
	}
	if v := msCell("DECIMAL", []byte("12.50")); v != "12.50" {
		t.Errorf("decimal: %v", v)
	}
	d := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	if v := msCell("DATE", d); v != "2024-05-06" {
		t.Errorf("date: %v", v)
	}
	if v := oraCell("DATE", d); v != "2024-05-06 07:08:09" {
		t.Errorf("ora date: %v", v)
	}
	if v := oraCell("RAW", []byte{0xde, 0xad}); v != `\xdead` {
		t.Errorf("raw: %v", v)
	}
	if v := oraCell("NUMBER", int64(1)<<60); v != "1152921504606846976" {
		t.Errorf("number besar harus string: %v", v)
	}
	if v := msTypeLabel("nvarchar", 100, 0, 0); v != "nvarchar(50)" {
		t.Errorf("nvarchar: %v", v)
	}
	if v := msTypeLabel("varchar", -1, 0, 0); v != "varchar(max)" {
		t.Errorf("varchar max: %v", v)
	}
}

func TestSplitStatements(t *testing.T) {
	eq := func(got []string, want ...string) {
		t.Helper()
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("got %q want %q", got, want)
		}
	}
	eq(SplitStatements(KindPostgres, "SELECT 1; -- c;\nSELECT ';' ; SELECT $$a;b$$;"), "SELECT 1", "-- c;\nSELECT ';'", "SELECT $$a;b$$")
	eq(SplitStatements(KindTiDB, "SELECT 1 # x;\n; SELECT 2"), "SELECT 1 # x;", "SELECT 2")
	eq(SplitStatements(KindMSSQL, "SELECT [a;b]; SELECT 2"), "SELECT [a;b]", "SELECT 2")
	eq(SplitStatements(KindOracle, "SELECT 1 FROM dual;\nBEGIN\n NULL;\n NULL;\nEND;\n/\nSELECT 2 FROM dual;"),
		"SELECT 1 FROM dual", "BEGIN\n NULL;\n NULL;\nEND;", "SELECT 2 FROM dual")
	eq(SplitStatements(KindSQLite, "SELECT 1; CREATE TRIGGER g AFTER INSERT ON t BEGIN INSERT INTO l VALUES (1); INSERT INTO l VALUES (2); END; SELECT 2;"),
		"SELECT 1", "CREATE TRIGGER g AFTER INSERT ON t BEGIN INSERT INTO l VALUES (1);\nINSERT INTO l VALUES (2);\nEND", "SELECT 2")
	eq(SplitStatements(KindPostgres, "  ;; "))
}

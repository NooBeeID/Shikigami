package dbclient

import (
	"errors"
	"regexp"
	"strings"
)

// sqlStmt adalah satu pernyataan SQL: Text asli (tanpa ';' penutup) dan Code,
// yaitu Text dengan string/komentar dikosongkan agar aman dipindai kata kuncinya.
type sqlStmt struct{ Text, Code string }

// splitSQL memecah teks menjadi pernyataan dengan menghormati kutip tunggal/ganda,
// backtick, komentar (-- , /* */, dan # untuk MySQL), serta dollar-quote PostgreSQL.
func splitSQL(text string, k Kind) []sqlStmt {
	k = k.base()
	var out []sqlStmt
	var raw, code strings.Builder
	flush := func() {
		t := strings.TrimSpace(raw.String())
		if t != "" && strings.TrimSpace(code.String()) != "" {
			out = append(out, sqlStmt{Text: t, Code: code.String()})
		}
		raw.Reset()
		code.Reset()
	}
	n := len(text)
	for i := 0; i < n; {
		c := text[i]
		switch {
		case c == ';':
			flush()
			i++
		case c == '-' && i+1 < n && text[i+1] == '-',
			c == '#' && k == KindMySQL:
			j := i
			for j < n && text[j] != '\n' {
				j++
			}
			raw.WriteString(text[i:j])
			code.WriteByte(' ')
			i = j
		case c == '/' && i+1 < n && text[i+1] == '*':
			j := strings.Index(text[i+2:], "*/")
			end := n
			if j >= 0 {
				end = i + 2 + j + 2
			}
			raw.WriteString(text[i:end])
			code.WriteByte(' ')
			i = end
		case c == '[' && (k == KindMSSQL || k == KindSQLite):
			// identifier berkurung siku; ']]' adalah ']' literal.
			j := i + 1
			for j < n {
				if text[j] == ']' {
					if j+1 < n && text[j+1] == ']' {
						j += 2
						continue
					}
					break
				}
				j++
			}
			if j >= n {
				j = n - 1
			}
			raw.WriteString(text[i : j+1])
			code.WriteString(" ")
			i = j + 1
		case (c == 'q' || c == 'Q') && k == KindOracle && i+2 < n && text[i+1] == '\'' && !isIdentByte(prevByte(text, i)) && !isSpaceByte(text[i+2]):
			// alternative quoting Oracle: q'[...]', q'{...}', q'<...>', q'(...)', q'!...!'.
			closer := text[i+2]
			switch closer {
			case '[':
				closer = ']'
			case '{':
				closer = '}'
			case '<':
				closer = '>'
			case '(':
				closer = ')'
			}
			stop := n
			if j := strings.Index(text[i+3:], string(closer)+"'"); j >= 0 {
				stop = i + 3 + j + 2
			}
			raw.WriteString(text[i:stop])
			code.WriteString(" ")
			i = stop
		case c == '\'' || c == '"' || (c == '`' && k != KindMSSQL && k != KindOracle):
			j := i + 1
			for j < n {
				if text[j] == '\\' && k == KindMySQL && c != '`' {
					j += 2
					continue
				}
				if text[j] == c {
					if j+1 < n && text[j+1] == c { // kutip ganda di dalam string
						j += 2
						continue
					}
					break
				}
				j++
			}
			if j >= n {
				j = n - 1
			}
			raw.WriteString(text[i : j+1])
			code.WriteString(" ")
			i = j + 1
		case c == '$' && k == KindPostgres:
			if tag, ok := dollarTag(text[i:]); ok {
				end := strings.Index(text[i+len(tag):], tag)
				stop := n
				if end >= 0 {
					stop = i + len(tag) + end + len(tag)
				}
				raw.WriteString(text[i:stop])
				code.WriteString(" ")
				i = stop
				continue
			}
			raw.WriteByte(c)
			code.WriteByte(c)
			i++
		default:
			raw.WriteByte(c)
			code.WriteByte(c)
			i++
		}
	}
	flush()
	return out
}

func prevByte(s string, i int) byte {
	if i == 0 {
		return ' '
	}
	return s[i-1]
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c == '#' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

var dollarRe = regexp.MustCompile(`^\$[A-Za-z_]?[A-Za-z0-9_]*\$`)

func dollarTag(s string) (string, bool) {
	m := dollarRe.FindString(s)
	return m, m != ""
}

var (
	roAllowed = map[string]bool{
		"SELECT": true, "WITH": true, "SHOW": true, "EXPLAIN": true, "VALUES": true,
		"TABLE": true, "DESCRIBE": true, "DESC": true,
	}
	reOutfile = regexp.MustCompile(`(?i)\binto\s+(outfile|dumpfile)\b`)

	// SQL Server/Oracle: hanya SELECT/WITH (EXPLAIN PLAN Oracle menulis ke PLAN_TABLE).
	roAllowedMSSQL  = map[string]bool{"SELECT": true, "WITH": true}
	roAllowedOracle = map[string]bool{"SELECT": true, "WITH": true}
	// SQLite: file dibuka mode=ro dan query_only=1, jadi PRAGMA aman dibiarkan.
	roAllowedSQLite = map[string]bool{"SELECT": true, "WITH": true, "EXPLAIN": true, "VALUES": true, "PRAGMA": true}
	reSQLiteTrigger = regexp.MustCompile(`(?is)^create\s+(temp(orary)?\s+)?trigger\b`)

	// SQL Server tidak punya transaksi read-only, jadi teks dipindai lebih ketat: SELECT INTO
	// membuat tabel, CTE bisa diikuti DML, dan OPEN* menjangkau server lain.
	reMSSQLWrite = regexp.MustCompile(`(?i)\b(into|insert|update|delete|merge|exec|execute|truncate|drop|alter|create|grant|revoke|openrowset|openquery|opendatasource|openxml|xp_\w+)\b`)

	rePLSQL      = regexp.MustCompile(`(?is)^(begin|declare)\b|^create\s+(or\s+replace\s+)?((non)?editionable\s+)?(procedure|function|package|trigger|type)\b`)
	reTrailSlash = regexp.MustCompile(`\n\s*/\s*$`)
)

// isSQLKind: jenis yang memakai jalur SQL (guard + satu pernyataan per eksekusi).
func isSQLKind(k Kind) bool {
	switch k.base() {
	case KindPostgres, KindMySQL, KindMSSQL, KindOracle, KindSQLite:
		return true
	}
	return false
}

// skipLeading membuang spasi dan komentar di awal teks.
func skipLeading(s string) string {
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		switch {
		case strings.HasPrefix(s, "--"):
			if i := strings.IndexByte(s, '\n'); i >= 0 {
				s = s[i+1:]
			} else {
				return ""
			}
		case strings.HasPrefix(s, "/*"):
			if i := strings.Index(s[2:], "*/"); i >= 0 {
				s = s[i+4:]
			} else {
				return ""
			}
		default:
			return s
		}
	}
}

// PrepareSQL memvalidasi teks (tepat satu pernyataan) dan, bila readOnly, memastikan
// pernyataan hanya membaca. Ini lapisan pertama; lapisan kedua adalah transaksi
// read-only di server.
func PrepareSQL(k Kind, text string, readOnly bool) (string, error) {
	k = k.base()
	if k == KindOracle {
		// Blok PL/SQL berisi ';' internal sehingga tidak boleh dipecah; ';' penutup wajib ada.
		if lead := skipLeading(text); rePLSQL.MatchString(lead) {
			if readOnly {
				return "", errors.New("mode read-only: blok PL/SQL dan CREATE PROCEDURE/FUNCTION/PACKAGE/TRIGGER ditolak. Matikan read-only di pengaturan koneksi bila memang perlu menulis")
			}
			return strings.TrimSpace(reTrailSlash.ReplaceAllString(strings.TrimSpace(lead), "")), nil
		}
	}
	if k == KindSQLite {
		// CREATE TRIGGER berisi ";" internal; jangan dipecah.
		if lead := skipLeading(text); reSQLiteTrigger.MatchString(lead) {
			if readOnly {
				return "", errors.New("mode read-only: CREATE TRIGGER ditolak")
			}
			return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(lead), ";")) + ";", nil
		}
	}
	stmts := splitSQL(text, k)
	switch {
	case len(stmts) == 0:
		return "", errors.New("query kosong")
	case len(stmts) > 1:
		return "", errors.New("jalankan satu pernyataan per eksekusi (terdeteksi lebih dari satu, dipisah ';')")
	}
	st := stmts[0]
	if readOnly {
		w := firstWord(st.Code)
		allowed, list := roAllowed, "SELECT/WITH/SHOW/EXPLAIN/VALUES/TABLE/DESCRIBE"
		switch k {
		case KindMSSQL:
			allowed, list = roAllowedMSSQL, "SELECT/WITH"
		case KindOracle:
			allowed, list = roAllowedOracle, "SELECT/WITH"
		case KindSQLite:
			allowed, list = roAllowedSQLite, "SELECT/WITH/EXPLAIN/VALUES/PRAGMA"
		}
		if !allowed[w] {
			if w == "" {
				w = "(tidak dikenal)"
			}
			return "", errors.New("mode read-only: perintah " + w + " ditolak; hanya " + list + " yang diizinkan. Matikan read-only di pengaturan koneksi bila memang perlu menulis")
		}
		if reOutfile.MatchString(st.Code) {
			return "", errors.New("mode read-only: INTO OUTFILE/DUMPFILE ditolak")
		}
		if k == KindMSSQL {
			if m := reMSSQLWrite.FindString(st.Code); m != "" {
				return "", errors.New("mode read-only: kata kunci " + strings.ToUpper(m) + " ditolak pada SQL Server (tidak ada transaksi read-only di server; gunakan login dengan hak baca saja untuk jaminan penuh). Matikan read-only di pengaturan koneksi bila memang perlu menulis")
			}
		}
	}
	return st.Text, nil
}

// QuoteIdent mengutip identifier SQL.
func QuoteIdent(k Kind, s string) string {
	k = k.base()
	switch k {
	case KindMySQL:
		return "`" + strings.ReplaceAll(s, "`", "``") + "`"
	case KindMSSQL:
		return "[" + strings.ReplaceAll(s, "]", "]]") + "]"
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

var (
	reSlashLine   = regexp.MustCompile(`(?m)^[ \t]*/[ \t]*\r?$`)
	reTrigEndCode = regexp.MustCompile(`(?i)\bend\s*$`)
)

// SplitStatements memecah skrip menjadi pernyataan untuk "jalankan semua". Aturan sama dengan
// PrepareSQL: Oracle memecah blok PL/SQL pada baris yang hanya berisi "/" (konvensi SQL*Plus),
// SQLite menyatukan CREATE TRIGGER yang berisi ";" internal.
func SplitStatements(k Kind, text string) []string {
	k = k.base()
	var out []string
	add := func(segment string) {
		for _, st := range splitSQL(segment, k) {
			out = append(out, st.Text)
		}
	}
	switch k {
	case KindOracle:
		for _, seg := range reSlashLine.Split(text, -1) {
			// Ambil pernyataan satu per satu; dari blok PL/SQL pertama, sisa segmen adalah satu blok.
			for rest := seg; ; {
				sts := splitSQL(rest, k)
				if len(sts) == 0 {
					break
				}
				first := sts[0]
				idx := strings.Index(rest, first.Text)
				if rePLSQL.MatchString(skipLeading(first.Text)) {
					out = append(out, strings.TrimSpace(rest[idx:]))
					break
				}
				out = append(out, first.Text)
				rest = rest[idx+len(first.Text):]
			}
		}
	case KindSQLite:
		stmts := splitSQL(text, k)
		for i := 0; i < len(stmts); i++ {
			st := stmts[i]
			if reSQLiteTrigger.MatchString(skipLeading(st.Text)) {
				merged := st.Text
				for !reTrigEndCode.MatchString(strings.TrimSpace(st.Code)) && i+1 < len(stmts) {
					i++
					st = stmts[i]
					merged += ";\n" + st.Text
				}
				out = append(out, merged)
				continue
			}
			out = append(out, st.Text)
		}
	default:
		add(text)
	}
	return out
}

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
		case c == '\'' || c == '"' || c == '`':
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
)

// PrepareSQL memvalidasi teks (tepat satu pernyataan) dan, bila readOnly, memastikan
// pernyataan hanya membaca. Ini lapisan pertama; lapisan kedua adalah transaksi
// read-only di server.
func PrepareSQL(k Kind, text string, readOnly bool) (string, error) {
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
		if !roAllowed[w] {
			if w == "" {
				w = "(tidak dikenal)"
			}
			return "", errors.New("mode read-only: perintah " + w + " ditolak; hanya SELECT/WITH/SHOW/EXPLAIN/VALUES/TABLE/DESCRIBE yang diizinkan. Matikan read-only di pengaturan koneksi bila memang perlu menulis")
		}
		if reOutfile.MatchString(st.Code) {
			return "", errors.New("mode read-only: INTO OUTFILE/DUMPFILE ditolak")
		}
	}
	return st.Text, nil
}

// QuoteIdent mengutip identifier SQL.
func QuoteIdent(k Kind, s string) string {
	if k == KindMySQL {
		return "`" + strings.ReplaceAll(s, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

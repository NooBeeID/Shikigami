package browserproxy

import (
	"html/template"
	"net/http"
)

type errorKind int

const (
	errHostNotAllowed errorKind = iota
	errBadGateway
	errInvalidSession
	errBadRequest
)

var errorTmpl = template.Must(template.New("err").Parse(`<!doctype html>
<html lang="id"><head><meta charset="utf-8"><title>{{.Title}}</title>
<style>body{font-family:system-ui,sans-serif;margin:2rem;color:#222}code{background:#eee;padding:2px 6px;border-radius:4px;word-break:break-all}</style>
</head><body><h1>{{.Title}}</h1><p>{{.Message}}</p>{{if .Detail}}<p><code>{{.Detail}}</code></p>{{end}}</body></html>`))

const maxErrorDetail = 300

// writeErrorPage membalas halaman galat. Semua nilai lewat html/template (escaping otomatis).
func writeErrorPage(w http.ResponseWriter, kind errorKind, detail string) {
	var status int
	var title, msg string
	switch kind {
	case errHostNotAllowed:
		status, title = http.StatusForbidden, "Host belum diizinkan"
		msg = "Host belum diizinkan. Browser internal hanya membuka localhost, 127.0.0.1, dan [::1]. Host lain harus ditambahkan ke allowlist browser internal terlebih dahulu."
	case errBadGateway:
		status, title = http.StatusBadGateway, "Tidak dapat terhubung ke target"
		msg = "Proxy gagal menghubungi server tujuan."
	case errInvalidSession:
		status, title = http.StatusForbidden, "Sesi tidak valid"
		msg = "Sesi browser tidak ditemukan atau sudah ditutup."
		detail = ""
	default:
		status, title = http.StatusBadRequest, "Permintaan tidak valid"
		msg = "Permintaan ke proxy tidak valid."
	}
	if r := []rune(detail); len(r) > maxErrorDetail {
		detail = string(r[:maxErrorDetail])
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.WriteHeader(status)
	_ = errorTmpl.Execute(w, map[string]string{"Title": title, "Message": msg, "Detail": detail})
}

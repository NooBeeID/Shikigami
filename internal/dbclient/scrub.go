package dbclient

import (
	"net/url"
	"regexp"
	"strings"
)

// Samaran rahasia untuk pesan galat/log.
const masked = "***"

var urlUserinfo = regexp.MustCompile(`(?i)([a-z][a-z0-9+.\-]*://)([^/\s@]*):([^/\s@]*)@`)

// maskURI menyamarkan password di URI (untuk ditampilkan).
func maskURI(u string) string {
	if u == "" {
		return ""
	}
	return urlUserinfo.ReplaceAllString(u, "${1}${2}:"+masked+"@")
}

// Scrub membuang password dan password-di-URI dari pesan galat. Dipanggil untuk
// setiap galat dari driver sebelum keluar dari paket.
func Scrub(msg string, c Connection) string {
	msg = urlUserinfo.ReplaceAllString(msg, "${1}${2}:"+masked+"@")
	secrets := []string{c.Password}
	if c.URI != "" {
		if u, err := url.Parse(c.URI); err == nil && u.User != nil {
			if p, ok := u.User.Password(); ok {
				secrets = append(secrets, p)
			}
		}
	}
	if c.Password != "" {
		secrets = append(secrets, url.QueryEscape(c.Password), url.PathEscape(c.Password))
	}
	for _, s := range secrets {
		if len(s) >= 3 {
			msg = strings.ReplaceAll(msg, s, masked)
		}
	}
	return msg
}

type scrubbedError struct{ msg string }

func (e *scrubbedError) Error() string { return e.msg }

// scrubErr membungkus galat dengan pesan tanpa rahasia (rantai galat asli dibuang
// karena bisa memuat DSN penuh; konteks tetap lewat context.Canceled/Deadline).
func scrubErr(err error, c Connection) error {
	if err == nil {
		return nil
	}
	return &scrubbedError{msg: Scrub(err.Error(), c)}
}

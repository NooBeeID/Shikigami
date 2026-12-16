package browserproxy

import (
	_ "embed"
	"encoding/json"
	"html"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

//go:embed helper.js
var helperJS string

var (
	attrRe    = regexp.MustCompile(`(?i)(\s(?:src|href|action)\s*=\s*)(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	headRe    = regexp.MustCompile(`(?i)<head(?:\s[^>]*)?>`)
	htmlTagRe = regexp.MustCompile(`(?i)<html(?:\s[^>]*)?>`)
	doctypeRe = regexp.MustCompile(`(?is)^\s*(?:<!doctype[^>]*>)?`)
)

type rewriteCtx struct {
	addr, sessionID, scheme, host string
	emuScript                     string
}

// proxyPathBase mengembalikan /p/<id>/<hostSegment>/ (berakhiran "/").
func proxyPathBase(addr, sessionID, scheme, host string) string {
	full := proxyURL(addr, Session{ID: sessionID, Target: &url.URL{Scheme: scheme, Host: host, Path: "/"}})
	return strings.TrimPrefix(full, "http://"+addr)
}

func (c rewriteCtx) base() string         { return proxyPathBase(c.addr, c.sessionID, c.scheme, c.host) }
func (c rewriteCtx) targetOrigin() string { return c.scheme + "://" + c.host }

func (c rewriteCtx) rewriteRef(ref string) string {
	if ref == "" || strings.HasPrefix(ref, "#") {
		return ref
	}
	if strings.HasPrefix(ref, "//") {
		ref = c.scheme + ":" + ref
	}
	if strings.HasPrefix(ref, "/") {
		if strings.HasPrefix(ref, PathPrefix+c.sessionID+"/") {
			return ref
		}
		return c.base() + ref[1:]
	}
	lower := strings.ToLower(ref)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(ref)
		if err != nil || u.Host == "" {
			return ref
		}
		out := proxyPathBase(c.addr, c.sessionID, strings.ToLower(u.Scheme), u.Host)
		p := u.EscapedPath()
		out += strings.TrimPrefix(p, "/")
		if u.RawQuery != "" {
			out += "?" + u.RawQuery
		}
		if u.Fragment != "" {
			out += "#" + u.EscapedFragment()
		}
		return out
	}
	return ref
}

func (c rewriteCtx) rewriteLocation(loc string) string { return c.rewriteRef(loc) }

func rewriteCSP(values []string) []string {
	var out []string
	for _, v := range values {
		var kept []string
		for _, d := range strings.Split(v, ";") {
			d = strings.TrimSpace(d)
			if d == "" {
				continue
			}
			name := strings.ToLower(strings.Fields(d)[0])
			if name == "frame-ancestors" || name == "upgrade-insecure-requests" {
				continue
			}
			kept = append(kept, d)
		}
		if len(kept) > 0 {
			out = append(out, strings.Join(kept, "; "))
		}
	}
	return out
}

func rewriteSetCookie(v string, c rewriteCtx) string {
	parts := strings.Split(v, ";")
	out := []string{strings.TrimSpace(parts[0])}
	for _, a := range parts[1:] {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		name, val, _ := strings.Cut(a, "=")
		name = strings.ToLower(strings.TrimSpace(name))
		switch name {
		case "domain", "secure", "partitioned", "path":
			continue
		case "samesite":
			if strings.EqualFold(strings.TrimSpace(val), "none") {
				continue
			}
		}
		out = append(out, a)
	}
	// Path tanpa hostSegment: cookie di-scope per sesi (bukan per host).
	out = append(out, "Path="+PathPrefix+c.sessionID+"/")
	return strings.Join(out, "; ")
}

// requestOrigin mengembalikan Origin yang dikirim ke upstream: origin halaman pemanggil
// (dari Referer berbentuk /p/<id>/<hostSegment>/...) bila ada, selain itu origin target.
// Dengan begitu request lintas-host (frontend -> API) membawa Origin frontend seperti browser asli.
func (c rewriteCtx) requestOrigin(referer string) string {
	prefix := "http://" + c.addr + PathPrefix + c.sessionID + "/"
	if strings.HasPrefix(referer, prefix) {
		seg, _, _ := strings.Cut(strings.TrimPrefix(referer, prefix), "/")
		if scheme, host, ok := parseHostSegment(seg); ok {
			return scheme + "://" + host
		}
	}
	return c.targetOrigin()
}

func (c rewriteCtx) rewriteRequestReferer(ref string) string {
	if ref == "" {
		return ref
	}
	prefix := "http://" + c.addr + c.base()
	if strings.HasPrefix(ref, prefix) {
		return c.targetOrigin() + "/" + strings.TrimPrefix(ref, prefix)
	}
	if strings.HasPrefix(ref, "http://"+c.addr+"/") || ref == "http://"+c.addr {
		return c.targetOrigin() + "/"
	}
	return ref
}

func editHTML(src []byte, c rewriteCtx, docPath string) []byte {
	// 1. Tulis ulang atribut absolut-root / protocol-relative sebelum suntikan.
	s := attrRe.ReplaceAllStringFunc(string(src), func(m string) string {
		sm := attrRe.FindStringSubmatch(m)
		var val, q string
		switch {
		case sm[2] != "" || strings.HasPrefix(m[len(sm[1]):], `"`):
			val, q = sm[2], `"`
		case sm[3] != "" || strings.HasPrefix(m[len(sm[1]):], `'`):
			val, q = sm[3], `'`
		default:
			val = sm[4]
		}
		if !strings.HasPrefix(val, "/") {
			return m
		}
		return sm[1] + q + c.rewriteRef(val) + q
	})

	// 2. Blok suntikan.
	// <base> memakai URL dokumen penuh (bukan root host) agar URL relatif dan #hash tetap benar.
	imp, _ := json.Marshal(map[string]any{"imports": map[string]string{
		"/":                            c.base(),
		PathPrefix + c.sessionID + "/": PathPrefix + c.sessionID + "/",
	}})
	impStr := strings.ReplaceAll(string(imp), "</", `<\/`)
	idJSON, _ := json.Marshal(c.sessionID)
	js := strings.ReplaceAll(helperJS, `"__SHIKIGAMI_SESSION_ID__"`, string(idJSON))
	js = strings.ReplaceAll(js, "__SHIKIGAMI_SESSION_ID__", c.sessionID)
	js = strings.ReplaceAll(js, "</script", `<\/script`)
	inject := `<base href="` + html.EscapeString(docPath) + `">` +
		`<script type="importmap">` + impStr + `</script>` +
		`<script>` + js + `</script>`
	inject += c.emuScript

	// 3. Titik sisip.
	pos := 0
	if loc := headRe.FindStringIndex(s); loc != nil {
		pos = loc[1]
	} else if loc := htmlTagRe.FindStringIndex(s); loc != nil {
		pos = loc[1]
	} else if loc := doctypeRe.FindStringIndex(s); loc != nil {
		pos = loc[1]
	}
	return []byte(s[:pos] + inject + s[pos:])
}

func isHTMLContentType(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	return mt == "text/html" || mt == "application/xhtml+xml"
}

func stripHopByHop(h http.Header) {
	for _, v := range h.Values("Connection") {
		for _, tok := range strings.Split(v, ",") {
			if tok = strings.TrimSpace(tok); tok != "" {
				h.Del(tok)
			}
		}
	}
	for _, k := range []string{"Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Proxy-Connection", "Te", "Trailer", "Transfer-Encoding", "Upgrade"} {
		h.Del(k)
	}
}

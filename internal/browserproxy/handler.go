package browserproxy

import (
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type handler struct {
	s  *Server
	tr *http.Transport
}

// NewHandler membuat handler reverse proxy untuk /p/<sessionId>/<hostSegment>/<path...>.
func NewHandler(s *Server) http.Handler {
	tr := &http.Transport{
		Proxy:               nil,
		DisableCompression:  true,
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		ForceAttemptHTTP2:   false,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     60 * time.Second,
	}
	return &handler{s: s, tr: tr}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, PathPrefix) {
		http.NotFound(w, r)
		return
	}
	id, seg, rest, ok := parseProxyPath(r.URL.EscapedPath())
	if !ok {
		writeErrorPage(w, errInvalidSession, "")
		return
	}
	if _, ok := h.s.lookupSession(id); !ok {
		writeErrorPage(w, errInvalidSession, "")
		return
	}
	addr := h.s.Addr()
	if addr == "" || r.Host != addr {
		writeErrorPage(w, errBadRequest, "Host tidak valid")
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		ou, err := url.Parse(origin)
		if origin == "null" || err != nil || ou.Host != addr {
			writeErrorPage(w, errBadRequest, "Origin tidak valid")
			return
		}
	}
	scheme, host, ok := parseHostSegment(seg)
	if !ok {
		writeErrorPage(w, errBadRequest, "Segmen host tidak valid")
		return
	}
	if !h.s.allowlist().Allowed(host) {
		writeErrorPage(w, errHostNotAllowed, host)
		return
	}
	c := rewriteCtx{addr: addr, sessionID: id, scheme: scheme, host: host}
	if isWebSocketUpgrade(r) {
		h.serveWebSocket(w, r, c, rest)
		return
	}
	h.serveHTTP(w, r, c, rest)
}

func (h *handler) serveHTTP(w http.ResponseWriter, r *http.Request, c rewriteCtx, rest string) {
	target, err := url.Parse(c.targetOrigin() + rest)
	if err != nil {
		writeErrorPage(w, errBadRequest, err.Error())
		return
	}
	target.RawQuery = r.URL.RawQuery
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), r.Body)
	if err != nil {
		writeErrorPage(w, errBadRequest, err.Error())
		return
	}
	out.ContentLength = r.ContentLength
	out.Host = c.host
	out.Header = r.Header.Clone()
	stripHopByHop(out.Header)
	out.Header.Set("Accept-Encoding", "identity")
	h.s.applyProfileHeaders(out, c.sessionID)
	if out.Header.Get("Origin") != "" {
		out.Header.Set("Origin", c.requestOrigin(r.Header.Get("Referer")))
	}
	if ref := out.Header.Get("Referer"); ref != "" {
		out.Header.Set("Referer", c.rewriteRequestReferer(ref))
	}

	resp, err := h.tr.RoundTrip(out)
	if err != nil {
		writeErrorPage(w, errBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()

	stripHopByHop(resp.Header)
	hdr := w.Header()
	for k, vs := range resp.Header {
		hdr[k] = append([]string(nil), vs...)
	}
	hdr.Del("X-Frame-Options")
	hdr.Del("Strict-Transport-Security")
	for _, k := range []string{"Content-Security-Policy", "Content-Security-Policy-Report-Only"} {
		if vs, ok := resp.Header[k]; ok {
			if nv := rewriteCSP(vs); len(nv) > 0 {
				hdr[k] = nv
			} else {
				hdr.Del(k)
			}
		}
	}
	if loc := hdr.Get("Location"); loc != "" {
		hdr.Set("Location", c.rewriteLocation(loc))
	}
	if cookies := hdr.Values("Set-Cookie"); len(cookies) > 0 {
		nc := make([]string, len(cookies))
		for i, v := range cookies {
			nc[i] = rewriteSetCookie(v, c)
		}
		hdr["Set-Cookie"] = nc
	}

	isHTML := isHTMLContentType(resp.Header.Get("Content-Type"))
	var body io.Reader = resp.Body
	decompressed := false
	if isHTML && strings.EqualFold(strings.TrimSpace(resp.Header.Get("Content-Encoding")), "gzip") {
		if gz, err := gzip.NewReader(resp.Body); err == nil {
			body = gz
			hdr.Del("Content-Encoding")
			hdr.Del("Content-Length")
			decompressed = true
		}
	}

	if isHTML && r.Method != http.MethodHead && resp.StatusCode != http.StatusNoContent &&
		resp.StatusCode != http.StatusNotModified && hdr.Get("Content-Encoding") == "" &&
		!(resp.ContentLength > MaxHTMLBytes && !decompressed) {
		buf, err := io.ReadAll(io.LimitReader(body, MaxHTMLBytes+1))
		if err != nil && len(buf) == 0 {
			writeErrorPage(w, errBadGateway, err.Error())
			return
		}
		if len(buf) > MaxHTMLBytes {
			if decompressed {
				hdr.Del("Content-Length")
			}
			w.WriteHeader(resp.StatusCode)
			_ = copyStream(w, io.MultiReader(strings.NewReader(string(buf)), body))
			return
		}
		docPath := c.base() + strings.TrimPrefix(rest, "/")
		if r.URL.RawQuery != "" {
			docPath += "?" + r.URL.RawQuery
		}
		c.emuScript = h.s.emulationInject(c.sessionID)
		edited := editHTML(buf, c, docPath)
		// HTML hasil suntikan bergantung pada profil emulasi sesi. Tanpa ini browser
		// memvalidasi ulang ke upstream (304) dan memakai salinan lama berisi profil lama.
		hdr.Set("Cache-Control", "no-store")
		hdr.Del("ETag")
		hdr.Del("Last-Modified")
		hdr.Del("Expires")
		hdr.Set("Content-Length", strconv.Itoa(len(edited)))
		w.WriteHeader(resp.StatusCode)
		w.Write(edited)
		return
	}

	w.WriteHeader(resp.StatusCode)
	_ = copyStream(w, body)
}

// copyStream menyalin dengan flush setelah setiap penulisan (SSE/chunked).
func copyStream(w http.ResponseWriter, src io.Reader) error {
	fl, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return werr
			}
			if fl != nil {
				fl.Flush()
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

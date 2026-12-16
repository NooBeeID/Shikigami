package browserproxy

import (
	"bufio"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

func headerHasToken(h http.Header, key, token string) bool {
	for _, v := range h.Values(key) {
		for _, t := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(t), token) {
				return true
			}
		}
	}
	return false
}

func isWebSocketUpgrade(r *http.Request) bool {
	return headerHasToken(r.Header, "Connection", "upgrade") && headerHasToken(r.Header, "Upgrade", "websocket")
}

// serveWebSocket: validasi sudah dilakukan pemanggil.
func (h *handler) serveWebSocket(w http.ResponseWriter, r *http.Request, c rewriteCtx, rest string) {
	hostname := c.host
	dialAddr := c.host
	if hn, _, err := net.SplitHostPort(c.host); err != nil {
		port := "80"
		if c.scheme == "https" {
			port = "443"
		}
		hostname = strings.Trim(c.host, "[]")
		dialAddr = net.JoinHostPort(hostname, port)
	} else {
		hostname = hn
	}

	var upstream net.Conn
	var err error
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if c.scheme == "https" {
		upstream, err = tls.DialWithDialer(dialer, "tcp", dialAddr, &tls.Config{ServerName: hostname})
	} else {
		upstream, err = dialer.Dial("tcp", dialAddr)
	}
	if err != nil {
		writeErrorPage(w, errBadGateway, err.Error())
		return
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		upstream.Close()
		http.Error(w, "hijack tidak didukung", http.StatusInternalServerError)
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		upstream.Close()
		return
	}
	_ = conn.SetDeadline(time.Time{})

	reqPath := rest
	if reqPath == "" {
		reqPath = "/"
	}
	if r.URL.RawQuery != "" {
		reqPath += "?" + r.URL.RawQuery
	}
	hdr := r.Header.Clone()
	h.s.applyProfileToHeader(hdr, c.sessionID)
	if hdr.Get("Origin") != "" {
		hdr.Set("Origin", c.targetOrigin())
	}
	if ref := hdr.Get("Referer"); ref != "" {
		hdr.Set("Referer", c.rewriteRequestReferer(ref))
	}
	bw := bufio.NewWriter(upstream)
	bw.WriteString("GET " + reqPath + " HTTP/1.1\r\n")
	bw.WriteString("Host: " + c.host + "\r\n")
	_ = hdr.WriteSubset(bw, map[string]bool{"Host": true})
	bw.WriteString("\r\n")
	if err := bw.Flush(); err != nil {
		conn.Close()
		upstream.Close()
		return
	}

	var once sync.Once
	closeAll := func() {
		once.Do(func() {
			conn.Close()
			upstream.Close()
		})
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		io.Copy(upstream, rw.Reader)
		closeAll()
	}()
	go func() {
		defer wg.Done()
		io.Copy(conn, upstream)
		closeAll()
	}()
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if _, ok := h.s.lookupSession(c.sessionID); !ok {
					closeAll()
					return
				}
			}
		}
	}()
	wg.Wait()
	close(done)
}

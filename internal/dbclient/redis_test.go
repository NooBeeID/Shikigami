package dbclient

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseRedisLine(t *testing.T) {
	cases := []struct {
		in   string
		want []string
		err  bool
	}{
		{"GET foo", []string{"GET", "foo"}, false},
		{`SET k "a b\n\x41"`, []string{"SET", "k", "a b\nA"}, false},
		{`SET k 'it\'s ok'`, []string{"SET", "k", "it's ok"}, false},
		{`  PING  `, []string{"PING"}, false},
		{`SET k ""`, []string{"SET", "k", ""}, false},
		{`GET "oops`, nil, true},
		{`GET "a"b`, nil, true},
	}
	for _, c := range cases {
		got, err := ParseRedisLine(c.in)
		if (err != nil) != c.err {
			t.Fatalf("%q: err=%v", c.in, err)
		}
		if !c.err && !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%q: got %#v want %#v", c.in, got, c.want)
		}
	}
}

func TestCheckRedisCommand(t *testing.T) {
	ro := []string{"GET k", "HGETALL h", "SCAN 0", "TTL k", "INFO", "CONFIG GET maxmemory", "client list", "XRANGE s - +", "KEYS *", "object encoding k", "EVAL_RO x 0"}
	for _, l := range ro {
		a, _ := ParseRedisLine(l)
		if err := CheckRedisCommand(a, true); err != nil {
			t.Errorf("%q harus lolos read-only: %v", l, err)
		}
	}
	bad := []string{"SET a b", "del a", "FLUSHALL", "CONFIG SET maxmemory 1", "CONFIG REWRITE", "EVAL \"return 1\" 0", "SCRIPT FLUSH", "client kill id 1", "ACL SETUSER x", "PUBLISH c m", "SORT k STORE d", "HSET h a b", "XADD s * a b", "DEBUG SLEEP 1", "SHUTDOWN", "MODULE LOAD x", "GETEX k PERSIST"}
	for _, l := range bad {
		a, _ := ParseRedisLine(l)
		if err := CheckRedisCommand(a, true); err == nil {
			t.Errorf("%q harus ditolak read-only", l)
		}
	}
	for _, l := range []string{"SELECT 1", "MULTI", "SUBSCRIBE c", "MONITOR", "AUTH x", "CLIENT SETNAME x"} {
		a, _ := ParseRedisLine(l)
		if CheckRedisCommand(a, false) == nil {
			t.Errorf("%q harus selalu ditolak", l)
		}
	}
	if a, _ := ParseRedisLine("SET a b"); CheckRedisCommand(a, false) != nil {
		t.Error("SET harus boleh bila read-only mati")
	}
	if _, err := ParseRedisScript("GET a\n# komentar\n\nSET b 1", true); err == nil {
		t.Error("skrip dengan perintah tulis harus ditolak seluruhnya")
	}
	if cmds, err := ParseRedisScript("GET a\n\nPING", true); err != nil || len(cmds) != 2 {
		t.Errorf("cmds=%v err=%v", cmds, err)
	}
}

// fakeRedis adalah server RESP2 minimal untuk menguji driver tanpa Redis sungguhan.
func fakeRedis(t *testing.T) (addr string, seen *[]string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var log []string
	seen = &log
	bulk := func(s string) string { return fmt.Sprintf("$%d\r\n%s\r\n", len(s), s) }
	arr := func(items ...string) string { return fmt.Sprintf("*%d\r\n", len(items)) + strings.Join(items, "") }
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
					var args []string
					for i := 0; i < n; i++ {
						l, _ := r.ReadString('\n')
						ln, _ := strconv.Atoi(strings.TrimSpace(l[1:]))
						buf := make([]byte, ln+2)
						if _, err := io.ReadFull(r, buf); err != nil {
							return
						}
						args = append(args, string(buf[:ln]))
					}
					cmd := strings.ToUpper(args[0])
					log = append(log, strings.Join(args, " "))
					var out string
					switch cmd {
					case "PING":
						out = "+PONG\r\n"
					case "INFO":
						if len(args) > 1 && args[1] == "keyspace" {
							out = bulk("# Keyspace\r\ndb0:keys=3,expires=1,avg_ttl=0\r\n")
						} else {
							out = bulk("redis_version:7.2.4\r\n")
						}
					case "CONFIG":
						out = arr(bulk("databases"), bulk("4"))
					case "COMMAND":
						name := strings.ToLower(args[2])
						flags := "+readonly\r\n"
						if name == "foowrite" {
							flags = "+write\r\n"
						}
						out = arr(arr(bulk(name), ":1\r\n", arr(flags), ":0\r\n", ":0\r\n", ":0\r\n"))
					case "SCAN":
						out = arr(bulk("0"), arr(bulk("user:2"), bulk("user:1"), bulk("cfg")))
					case "TYPE":
						if args[1] == "cfg" {
							out = "+hash\r\n"
						} else {
							out = "+string\r\n"
						}
					case "PTTL":
						if args[1] == "user:1" {
							out = ":5000\r\n"
						} else {
							out = ":-1\r\n"
						}
					case "STRLEN":
						out = ":5\r\n"
					case "GETRANGE":
						out = bulk("hello")
					case "HLEN":
						out = ":2\r\n"
					case "HSCAN":
						out = arr(bulk("0"), arr(bulk("a"), bulk("1"), bulk("b"), bulk("")))
					case "GET":
						if args[1] == "missing" {
							out = "$-1\r\n"
						} else {
							out = bulk("val")
						}
					case "FOOWRITE":
						out = "+OK\r\n"
					case "HGETALL":
						out = arr(bulk("f"), bulk("v"))
					case "BOOM":
						out = "-ERR kaboom\r\n"
					default:
						out = "-ERR unknown command '" + cmd + "'\r\n"
					}
					c.Write([]byte(out))
				}
			}(c)
		}
	}()
	return ln.Addr().String(), seen
}

func TestRedisDriverAgainstFake(t *testing.T) {
	addr, seen := fakeRedis(t)
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)
	drv, err := factories[KindRedis](Connection{Kind: KindRedis, Host: host, Port: port, TimeoutSec: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer drv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	info, err := drv.Ping(ctx)
	if err != nil || info != "Redis 7.2.4" {
		t.Fatalf("ping: %q %v", info, err)
	}
	dbs, err := drv.Browse(ctx, BrowseReq{Op: "databases"})
	if err != nil || len(dbs.Items) != 4 || dbs.Items[0].Meta["keys"] != int64(3) {
		t.Fatalf("databases: %+v %v", dbs, err)
	}
	ks, err := drv.Browse(ctx, BrowseReq{Op: "keys", Pattern: "*"})
	if err != nil || len(ks.Items) != 3 || ks.NextCursor != "" {
		t.Fatalf("keys: %+v %v", ks, err)
	}
	if ks.Items[0].Name != "cfg" || ks.Items[0].Meta["type"] != "hash" || ks.Items[1].Meta["ttl"] != int64(5000) || ks.Items[2].Meta["ttl"] != int64(-1) {
		t.Fatalf("meta: %+v", ks.Items)
	}
	v, err := drv.Browse(ctx, BrowseReq{Op: "value", Table: "cfg"})
	if err != nil || v.Items[0].Meta["size"] != int64(2) {
		t.Fatalf("value: %+v %v", v, err)
	}
	pairs := v.Items[0].Meta["value"].([][]any)
	if len(pairs) != 2 || pairs[1][1] != "" {
		t.Fatalf("pairs: %v", pairs)
	}

	q := func(text string, readOnly bool) (*Result, error) {
		return drv.Query(ctx, QueryReq{Text: text, readOnly: readOnly, timeout: 5 * time.Second}, 100)
	}
	r, err := q("GET a\nGET missing\nBOOM", true)
	if err != nil || r.Kind != "redis" || r.RowCount != 3 {
		t.Fatalf("query: %+v %v", r, err)
	}
	// GET missing -> nil (ok); BOOM -> error terformat
	es := r.Value.([]RedisEntry)
	if es[0].Reply != "val" || !es[1].OK || es[1].Reply != nil || es[2].OK || !strings.Contains(es[2].Error, "kaboom") {
		t.Fatalf("entries: %+v", es)
	}
	before := len(*seen)
	if _, err := q("FOOWRITE x", true); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("FOOWRITE harus ditolak lewat flag server: %v", err)
	}
	for _, l := range (*seen)[before:] {
		if strings.HasPrefix(strings.ToUpper(l), "FOOWRITE") {
			t.Fatal("perintah tulis terkirim ke server")
		}
	}
	if _, err := q("FOOWRITE x", false); err != nil {
		t.Fatalf("mode tulis: %v", err)
	}
}

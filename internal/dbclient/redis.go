package dbclient

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/maintnotifications"
)

// quietLogger membungkam log internal go-redis (galat dial sudah kita kembalikan ke UI).
type quietLogger struct{}

func (quietLogger) Printf(context.Context, string, ...interface{}) {}

func init() {
	redis.SetLogger(quietLogger{})
	registerDriver(KindRedis, func(c Connection) (Driver, error) {
		d := &redisDriver{c: c, clients: map[int]*redis.Client{}, flags: map[string]bool{}}
		if _, err := d.options(0); err != nil {
			return nil, err
		}
		d.baseDB, _ = strconv.Atoi(c.Database)
		if c.URI != "" {
			if p, perr := redis.ParseURL(c.URI); perr == nil {
				d.baseDB = p.DB
			}
		}
		return d, nil
	})
}

type redisDriver struct {
	c       Connection
	mu      sync.Mutex
	clients map[int]*redis.Client
	baseDB  int             // DB bawaan (dari URI atau field Database)
	flags   map[string]bool // cache: perintah -> ditandai write/admin oleh server
}

func (d *redisDriver) options(db int) (*redis.Options, error) {
	var o *redis.Options
	if d.c.URI != "" {
		var err error
		o, err = redis.ParseURL(d.c.URI)
		if err != nil {
			return nil, errors.New("URI Redis tidak valid")
		}
		if d.c.TLS && o.TLSConfig == nil {
			o.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		}
	} else {
		o = &redis.Options{
			Addr:     net.JoinHostPort(d.c.Host, strconv.Itoa(d.c.Port)),
			Username: d.c.User,
			Password: d.c.Password,
		}
		if d.c.TLS {
			o.TLSConfig = &tls.Config{ServerName: d.c.Host, MinVersion: tls.VersionTLS12}
		}
	}
	if o.TLSConfig != nil && d.c.TLSSkipVer {
		o.TLSConfig.InsecureSkipVerify = true
	}
	o.DB = db
	o.Protocol = 2 // balasan array datar seperti redis-cli
	o.DialTimeout = 10 * time.Second
	o.ReadTimeout = time.Duration(d.c.timeoutSec()+5) * time.Second
	o.WriteTimeout = 10 * time.Second
	o.ContextTimeoutEnabled = true
	o.PoolSize = 4
	o.MaxRetries = 0
	o.DisableIdentity = true
	o.MaintNotificationsConfig = &maintnotifications.Config{Mode: maintnotifications.ModeDisabled}
	return o, nil
}

// client mengembalikan klien untuk indeks DB (satu klien/pool per DB; SELECT tidak dipakai).
func (d *redisDriver) client(db int) (*redis.Client, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if c, ok := d.clients[db]; ok {
		return c, nil
	}
	o, err := d.options(db)
	if err != nil {
		return nil, err
	}
	c := redis.NewClient(o)
	d.clients[db] = c
	return c, nil
}

func (d *redisDriver) dbIndex(s string) (int, error) {
	if s == "" {
		return d.baseDB, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 1024 {
		return 0, fmt.Errorf("indeks database Redis %q tidak valid", s)
	}
	return n, nil
}

func (d *redisDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for k, c := range d.clients {
		c.Close()
		delete(d.clients, k)
	}
	return nil
}

func (d *redisDriver) Ping(ctx context.Context) (string, error) {
	db, err := d.dbIndex("")
	if err != nil {
		return "", err
	}
	c, err := d.client(db)
	if err != nil {
		return "", err
	}
	if err := c.Ping(ctx).Err(); err != nil {
		return "", err
	}
	info, err := c.Info(ctx, "server").Result()
	if err == nil {
		for _, ln := range strings.Split(info, "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(ln), "redis_version:"); ok {
				return "Redis " + v, nil
			}
		}
	}
	return "Redis (PING ok)", nil
}

// ---- browse ----

func (d *redisDriver) Browse(ctx context.Context, req BrowseReq) (*BrowseResult, error) {
	db, err := d.dbIndex(req.Database)
	if err != nil {
		return nil, err
	}
	c, err := d.client(db)
	if err != nil {
		return nil, err
	}
	switch req.Op {
	case "databases":
		return d.browseDatabases(ctx, c)
	case "keys":
		return d.browseKeys(ctx, c, req)
	case "value":
		return d.browseValue(ctx, c, req.Table)
	}
	return nil, fmt.Errorf("operasi browse %q tidak didukung untuk Redis", req.Op)
}

func (d *redisDriver) browseDatabases(ctx context.Context, c *redis.Client) (*BrowseResult, error) {
	if err := c.Ping(ctx).Err(); err != nil {
		return nil, err
	}
	n := 16
	if r, err := c.ConfigGet(ctx, "databases").Result(); err == nil {
		if v, ok := r["databases"]; ok {
			if k, err := strconv.Atoi(v); err == nil && k > 0 && k <= 1024 {
				n = k
			}
		}
	}
	counts := map[int]int64{}
	if info, err := c.Info(ctx, "keyspace").Result(); err == nil {
		for _, ln := range strings.Split(info, "\n") {
			ln = strings.TrimSpace(ln)
			if !strings.HasPrefix(ln, "db") {
				continue
			}
			name, rest, ok := strings.Cut(ln, ":")
			if !ok {
				continue
			}
			idx, err := strconv.Atoi(strings.TrimPrefix(name, "db"))
			if err != nil {
				continue
			}
			for _, kv := range strings.Split(rest, ",") {
				if v, ok := strings.CutPrefix(kv, "keys="); ok {
					counts[idx], _ = strconv.ParseInt(v, 10, 64)
				}
			}
			if idx >= n {
				n = idx + 1
			}
		}
	}
	res := &BrowseResult{}
	for i := 0; i < n; i++ {
		res.Items = append(res.Items, Item{Name: strconv.Itoa(i), Kind: "database", Meta: map[string]any{"keys": counts[i]}})
	}
	return res, nil
}

func (d *redisDriver) browseKeys(ctx context.Context, c *redis.Client, req BrowseReq) (*BrowseResult, error) {
	want := req.Count
	if want <= 0 {
		want = 200
	}
	if want > 1000 {
		want = 1000
	}
	pattern := req.Pattern
	if pattern == "" {
		pattern = "*"
	}
	cursor, err := strconv.ParseUint(orDefault(req.Cursor, "0"), 10, 64)
	if err != nil {
		return nil, errors.New("cursor tidak valid")
	}
	seen := map[string]bool{}
	var keys []string
	// SCAN bertahap: satu panggilan bisa kosong walau masih ada key; batasi iterasi.
	for iter := 0; iter < 200 && len(keys) < want; iter++ {
		ks, next, err := c.Scan(ctx, cursor, pattern, 500).Result()
		if err != nil {
			return nil, err
		}
		for _, k := range ks {
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	sort.Strings(keys)
	res := &BrowseResult{Items: make([]Item, 0, len(keys))}
	if cursor != 0 {
		res.NextCursor = strconv.FormatUint(cursor, 10)
	}
	if len(keys) == 0 {
		return res, nil
	}
	pipe := c.Pipeline()
	types := make([]*redis.StatusCmd, len(keys))
	ttls := make([]*redis.DurationCmd, len(keys))
	for i, k := range keys {
		types[i] = pipe.Type(ctx, k)
		ttls[i] = pipe.PTTL(ctx, k)
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	for i, k := range keys {
		ttl := int64(-1)
		if v, err := ttls[i].Result(); err == nil {
			ttl = redisTTLms(v)
		}
		res.Items = append(res.Items, Item{Name: k, Kind: "key", Meta: map[string]any{"type": types[i].Val(), "ttl": ttl}})
	}
	return res, nil
}

// redisTTLms: go-redis memetakan -1 (tanpa TTL) dan -2 (tak ada) ke durasi -1ns/-2ns.
func redisTTLms(d time.Duration) int64 {
	switch d {
	case -1:
		return -1
	case -2:
		return -2
	}
	return d.Milliseconds()
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

const redisPeek = 100 // elemen yang diambil per koleksi pada pratinjau nilai

func (d *redisDriver) browseValue(ctx context.Context, c *redis.Client, key string) (*BrowseResult, error) {
	if key == "" {
		return nil, errors.New("key wajib diisi")
	}
	typ, err := c.Type(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	meta := map[string]any{"type": typ}
	if v, err := c.PTTL(ctx, key).Result(); err == nil {
		meta["ttl"] = redisTTLms(v)
	}
	var value any
	var size int64 = -1
	truncated := false
	switch typ {
	case "none":
		return nil, errors.New("key tidak ada (mungkin sudah kedaluwarsa)")
	case "string":
		size, _ = c.StrLen(ctx, key).Result()
		s, err := c.GetRange(ctx, key, 0, MaxCellBytes-1).Result()
		if err != nil {
			return nil, err
		}
		truncated = size > int64(len(s))
		value = bytesToCell([]byte(s))
	case "hash":
		size, _ = c.HLen(ctx, key).Result()
		kv, _, err := c.HScan(ctx, key, 0, "*", redisPeek).Result()
		if err != nil {
			return nil, err
		}
		pairs := make([][]any, 0, len(kv)/2)
		for i := 0; i+1 < len(kv) && len(pairs) < redisPeek; i += 2 {
			pairs = append(pairs, []any{redisStr(kv[i]), redisStr(kv[i+1])})
		}
		truncated = size > int64(len(pairs))
		value = pairs
	case "list":
		size, _ = c.LLen(ctx, key).Result()
		l, err := c.LRange(ctx, key, 0, redisPeek-1).Result()
		if err != nil {
			return nil, err
		}
		truncated = size > int64(len(l))
		value = redisStrs(l)
	case "set":
		size, _ = c.SCard(ctx, key).Result()
		l, _, err := c.SScan(ctx, key, 0, "*", redisPeek).Result()
		if err != nil {
			return nil, err
		}
		if len(l) > redisPeek {
			l = l[:redisPeek]
		}
		truncated = size > int64(len(l))
		value = redisStrs(l)
	case "zset":
		size, _ = c.ZCard(ctx, key).Result()
		z, err := c.ZRangeWithScores(ctx, key, 0, redisPeek-1).Result()
		if err != nil {
			return nil, err
		}
		pairs := make([][]any, 0, len(z))
		for _, m := range z {
			pairs = append(pairs, []any{redisStr(fmt.Sprint(m.Member)), safeFloat(m.Score)})
		}
		truncated = size > int64(len(pairs))
		value = pairs
	case "stream":
		size, _ = c.XLen(ctx, key).Result()
		ms, err := c.XRangeN(ctx, key, "-", "+", 50).Result()
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(ms))
		for _, m := range ms {
			f := make([][]any, 0, len(m.Values))
			for k, v := range m.Values {
				f = append(f, []any{redisStr(k), redisStr(fmt.Sprint(v))})
			}
			sort.Slice(f, func(i, j int) bool { return fmt.Sprint(f[i][0]) < fmt.Sprint(f[j][0]) })
			out = append(out, map[string]any{"id": m.ID, "fields": f})
		}
		truncated = size > int64(len(out))
		value = out
	default:
		value = nil
		meta["unsupported"] = true
	}
	meta["size"] = size
	meta["value"] = value
	meta["truncated"] = truncated
	return &BrowseResult{Items: []Item{{Name: key, Kind: "key", Meta: meta}}}, nil
}

func redisStr(s string) string {
	out, _ := clipString(bytesToCell([]byte(s)), MaxCellBytes)
	return out
}

func redisStrs(l []string) []string {
	out := make([]string, len(l))
	for i, s := range l {
		out[i] = redisStr(s)
	}
	return out
}

// ---- query (konsol) ----

// redisReply memetakan balasan go-redis ke nilai JSON dengan batas ukuran/kedalaman.
func redisReply(v any, bud *budget, depth int) any {
	if bud.exhausted() || depth > 8 {
		return TruncMarker
	}
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		s := redisStr(x)
		bud.take(len(s) + 2)
		return s
	case int64:
		bud.take(8)
		return safeInt(x)
	case float64:
		bud.take(8)
		return safeFloat(x)
	case bool:
		return x
	case []any:
		out := make([]any, 0, len(x))
		for i, e := range x {
			if i >= 1000 {
				out = append(out, fmt.Sprintf("… %d elemen lagi (terpotong)", len(x)-i))
				break
			}
			out = append(out, redisReply(e, bud, depth+1))
		}
		return out
	case map[any]any:
		out := make([]any, 0, len(x)*2)
		for k, e := range x {
			out = append(out, redisReply(k, bud, depth+1), redisReply(e, bud, depth+1))
		}
		return out
	}
	return redisStr(fmt.Sprint(v))
}

// serverFlagged memeriksa flag write/admin lewat COMMAND INFO (di-cache); galat -> false.
func (d *redisDriver) serverFlagged(ctx context.Context, c *redis.Client, name string) bool {
	name = strings.ToLower(name)
	d.mu.Lock()
	v, ok := d.flags[name]
	d.mu.Unlock()
	if ok {
		return v
	}
	res, err := c.Do(ctx, "COMMAND", "INFO", name).Result()
	flagged := false
	if arr, ok := res.([]any); err == nil && ok && len(arr) > 0 {
		if info, ok := arr[0].([]any); ok && len(info) > 2 {
			if fl, ok := info[2].([]any); ok {
				for _, f := range fl {
					s := strings.ToLower(fmt.Sprint(f))
					if s == "write" || s == "admin" {
						flagged = true
					}
				}
			}
		}
	}
	if err == nil {
		d.mu.Lock()
		d.flags[name] = flagged
		d.mu.Unlock()
	}
	return flagged
}

func (d *redisDriver) Query(ctx context.Context, req QueryReq, limit int) (*Result, error) {
	cmds, err := ParseRedisScript(req.Text, req.ReadOnly())
	if err != nil {
		return nil, err
	}
	db, err := d.dbIndex(req.Database)
	if err != nil {
		return nil, err
	}
	c, err := d.client(db)
	if err != nil {
		return nil, err
	}
	if req.ReadOnly() {
		for _, a := range cmds {
			name := strings.ToUpper(a[0])
			if _, family := redisReadSubs[name]; family {
				continue // sudah divalidasi per subperintah
			}
			if d.serverFlagged(ctx, c, a[0]) {
				return nil, fmt.Errorf("mode read-only: %s ditandai sebagai perintah tulis/admin oleh server. Matikan read-only di pengaturan koneksi bila memang perlu", name)
			}
		}
	}
	// Perintah memblokir (BLPOP, XREAD BLOCK, ...) tidak berhenti hanya karena ctx dibatalkan:
	// go-redis menunggu balasan sampai ReadTimeout. Jalankan di klien khusus sekali pakai
	// lalu tutup saat ctx selesai, sehingga pembacaan yang tertahan benar-benar terputus.
	qo, err := d.options(db)
	if err != nil {
		return nil, err
	}
	qo.PoolSize = 1
	qc := redis.NewClient(qo)
	stop := context.AfterFunc(ctx, func() { qc.Close() })
	defer func() { stop(); qc.Close() }()

	bud := newBudget()
	entries := make([]RedisEntry, 0, len(cmds))
	res := &Result{Kind: "redis"}
	for _, a := range cmds {
		args := make([]any, len(a))
		for i, s := range a {
			args[i] = s
		}
		t0 := time.Now()
		v, err := qc.Do(ctx, args...).Result()
		e := RedisEntry{Command: redisDisplay(a), DurationMs: time.Since(t0).Milliseconds()}
		switch {
		case err == nil:
			e.OK = true
			e.Reply = redisReply(v, bud, 0)
		case errors.Is(err, redis.Nil):
			e.OK = true
		case ctx.Err() != nil:
			return nil, ctx.Err()
		default:
			var re redis.Error
			if errors.As(err, &re) {
				e.Error = re.Error()
			} else {
				return nil, err
			}
		}
		entries = append(entries, e)
		if bud.exhausted() {
			res.Truncated = true
			res.TruncReason = "hasil dipotong: melewati batas ukuran respons"
			break
		}
	}
	res.Value = entries
	res.RowCount = len(entries)
	return res, nil
}

// RedisEntry adalah hasil satu perintah konsol.
type RedisEntry struct {
	Command    string `json:"command"`
	OK         bool   `json:"ok"`
	Reply      any    `json:"reply"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"durationMs"`
}

// redisDisplay menyusun ulang perintah untuk ditampilkan (argumen berspasi dikutip).
func redisDisplay(a []string) string {
	parts := make([]string, len(a))
	for i, s := range a {
		if s == "" || strings.ContainsAny(s, " \t\"'\\") {
			parts[i] = strconv.Quote(s)
		} else {
			parts[i] = s
		}
	}
	return strings.Join(parts, " ")
}

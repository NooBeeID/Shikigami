package dbclient

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseRedisLine memecah satu baris perintah menjadi argumen. Mendukung kutip
// ganda (escape \n \r \t \\ \" \xHH) dan kutip tunggal (hanya \'), seperti redis-cli.
func ParseRedisLine(line string) ([]string, error) {
	var args []string
	var cur strings.Builder
	in := false
	rs := []byte(line)
	for i := 0; i < len(rs); {
		c := rs[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			if in {
				args = append(args, cur.String())
				cur.Reset()
				in = false
			}
			i++
		case c == '"':
			in = true
			i++
			closed := false
			for i < len(rs) {
				c = rs[i]
				if c == '\\' && i+1 < len(rs) {
					i++
					switch rs[i] {
					case 'n':
						cur.WriteByte('\n')
					case 'r':
						cur.WriteByte('\r')
					case 't':
						cur.WriteByte('\t')
					case 'b':
						cur.WriteByte('\b')
					case 'a':
						cur.WriteByte(7)
					case 'x':
						if i+2 < len(rs) {
							if v, err := strconv.ParseUint(string(rs[i+1:i+3]), 16, 8); err == nil {
								cur.WriteByte(byte(v))
								i += 2
								break
							}
						}
						cur.WriteByte('x')
					default:
						cur.WriteByte(rs[i])
					}
					i++
					continue
				}
				if c == '"' {
					closed = true
					i++
					break
				}
				cur.WriteByte(c)
				i++
			}
			if !closed {
				return nil, fmt.Errorf("kutip ganda tidak ditutup")
			}
			if i < len(rs) && rs[i] != ' ' && rs[i] != '\t' {
				return nil, fmt.Errorf("setelah kutip penutup harus spasi")
			}
		case c == '\'':
			in = true
			i++
			closed := false
			for i < len(rs) {
				c = rs[i]
				if c == '\\' && i+1 < len(rs) && rs[i+1] == '\'' {
					cur.WriteByte('\'')
					i += 2
					continue
				}
				if c == '\'' {
					closed = true
					i++
					break
				}
				cur.WriteByte(c)
				i++
			}
			if !closed {
				return nil, fmt.Errorf("kutip tunggal tidak ditutup")
			}
			if i < len(rs) && rs[i] != ' ' && rs[i] != '\t' {
				return nil, fmt.Errorf("setelah kutip penutup harus spasi")
			}
		default:
			in = true
			cur.WriteByte(c)
			i++
		}
	}
	if in {
		args = append(args, cur.String())
	}
	return args, nil
}

// Perintah yang selalu ditolak karena mengubah state koneksi bersama (pool),
// membuka aliran, atau mengganti identitas sesi.
var redisAlwaysBlocked = setOf("SELECT", "MULTI", "EXEC", "DISCARD", "WATCH", "UNWATCH",
	"SUBSCRIBE", "PSUBSCRIBE", "SSUBSCRIBE", "UNSUBSCRIBE", "PUNSUBSCRIBE", "SUNSUBSCRIBE",
	"MONITOR", "AUTH", "HELLO", "QUIT", "RESET", "SYNC", "PSYNC", "READONLY", "READWRITE", "ASKING", "WAIT", "WAITAOF")

// Perintah tulis/admin yang ditolak di mode read-only (daftar blokir statis; lapisan
// kedua memeriksa flag "write"/"admin" dari COMMAND INFO server).
var redisWriteBlocked = setOf(
	"SET", "SETNX", "SETEX", "PSETEX", "MSET", "MSETNX", "APPEND", "SETRANGE", "GETSET", "GETDEL", "GETEX", "SETBIT", "BITFIELD", "BITOP",
	"INCR", "INCRBY", "INCRBYFLOAT", "DECR", "DECRBY", "DEL", "UNLINK", "EXPIRE", "EXPIREAT", "PEXPIRE", "PEXPIREAT", "PERSIST",
	"RENAME", "RENAMENX", "MOVE", "COPY", "RESTORE", "SORT", "TOUCH",
	"HSET", "HSETNX", "HMSET", "HDEL", "HINCRBY", "HINCRBYFLOAT", "HEXPIRE", "HPEXPIRE", "HPERSIST", "HGETDEL", "HGETEX", "HSETEX",
	"LPUSH", "RPUSH", "LPUSHX", "RPUSHX", "LPOP", "RPOP", "LINSERT", "LSET", "LREM", "LTRIM", "LMOVE", "RPOPLPUSH", "BLPOP", "BRPOP", "BLMOVE", "BRPOPLPUSH", "LMPOP", "BLMPOP",
	"SADD", "SREM", "SPOP", "SMOVE", "SINTERSTORE", "SUNIONSTORE", "SDIFFSTORE",
	"ZADD", "ZREM", "ZINCRBY", "ZPOPMIN", "ZPOPMAX", "BZPOPMIN", "BZPOPMAX", "BZMPOP", "ZMPOP", "ZREMRANGEBYRANK", "ZREMRANGEBYSCORE", "ZREMRANGEBYLEX",
	"ZUNIONSTORE", "ZINTERSTORE", "ZDIFFSTORE", "ZRANGESTORE",
	"PFADD", "PFMERGE", "GEOADD", "GEOSEARCHSTORE", "GEORADIUS", "GEORADIUSBYMEMBER",
	"XADD", "XDEL", "XTRIM", "XGROUP", "XACK", "XCLAIM", "XAUTOCLAIM", "XREADGROUP", "XSETID",
	"FLUSHDB", "FLUSHALL", "SWAPDB", "EVAL", "EVALSHA", "FCALL", "SCRIPT", "FUNCTION", "SAVE", "BGSAVE", "BGREWRITEAOF", "SHUTDOWN", "DEBUG",
	"REPLICAOF", "SLAVEOF", "FAILOVER", "MODULE", "PUBLISH", "SPUBLISH", "RESTORE-ASKING", "MIGRATE",
)

// Perintah berinduk subperintah: hanya subperintah baca berikut yang boleh (mode read-only).
var redisReadSubs = map[string]map[string]bool{
	"CONFIG":  setOf("GET"),
	"CLIENT":  setOf("LIST", "INFO", "GETNAME", "ID"),
	"MEMORY":  setOf("USAGE", "STATS", "DOCTOR", "MALLOC-STATS"),
	"OBJECT":  setOf("ENCODING", "FREQ", "IDLETIME", "REFCOUNT", "HELP"),
	"XINFO":   setOf("STREAM", "GROUPS", "CONSUMERS", "HELP"),
	"SLOWLOG": setOf("GET", "LEN"),
	"COMMAND": setOf("COUNT", "DOCS", "INFO", "LIST", "GETKEYS", "GETKEYSANDFLAGS"),
	"LATENCY": setOf("LATEST", "HISTORY", "DOCTOR", "GRAPH"),
	"ACL":     setOf("WHOAMI", "CAT"),
	"CLUSTER": setOf("INFO", "NODES", "SLOTS", "SHARDS", "KEYSLOT", "COUNTKEYSINSLOT", "GETKEYSINSLOT", "MYID"),
	"PUBSUB":  setOf("CHANNELS", "NUMSUB", "NUMPAT", "SHARDCHANNELS", "SHARDNUMSUB"),
	"MODULE":  setOf("LIST"),
}

// Subperintah CLIENT yang boleh walau mode tulis (sisanya mengubah state koneksi bersama).
var redisClientSafe = setOf("LIST", "INFO", "GETNAME", "ID", "KILL", "UNPAUSE", "PAUSE")

func setOf(s ...string) map[string]bool {
	m := make(map[string]bool, len(s))
	for _, x := range s {
		m[x] = true
	}
	return m
}

// CheckRedisCommand memvalidasi satu perintah terhadap daftar blokir. Pemeriksaan
// flag dari server (COMMAND INFO) dilakukan terpisah oleh driver.
func CheckRedisCommand(args []string, readOnly bool) error {
	if len(args) == 0 {
		return fmt.Errorf("perintah kosong")
	}
	name := strings.ToUpper(args[0])
	if redisAlwaysBlocked[name] {
		return fmt.Errorf("perintah %s tidak didukung di konsol (mengubah state koneksi bersama atau membuka aliran)", name)
	}
	sub := ""
	if len(args) > 1 {
		sub = strings.ToUpper(args[1])
	}
	if name == "CLIENT" && !redisClientSafe[sub] {
		return fmt.Errorf("CLIENT %s tidak didukung di konsol", sub)
	}
	if !readOnly {
		return nil
	}
	if subs, ok := redisReadSubs[name]; ok {
		if !subs[sub] {
			return fmt.Errorf("mode read-only: %s %s ditolak. Matikan read-only di pengaturan koneksi bila memang perlu", name, sub)
		}
		return nil
	}
	if redisWriteBlocked[name] {
		return fmt.Errorf("mode read-only: perintah tulis %s ditolak. Matikan read-only di pengaturan koneksi bila memang perlu", name)
	}
	return nil
}

// ParseRedisScript memecah teks konsol (satu perintah per baris; baris kosong dan
// yang diawali '#' dilewati) menjadi daftar perintah, memvalidasi semuanya dulu.
func ParseRedisScript(text string, readOnly bool) ([][]string, error) {
	var cmds [][]string
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		args, err := ParseRedisLine(line)
		if err != nil {
			return nil, fmt.Errorf("baris %d: %v", i+1, err)
		}
		if len(args) == 0 {
			continue
		}
		if err := CheckRedisCommand(args, readOnly); err != nil {
			return nil, fmt.Errorf("baris %d: %v", i+1, err)
		}
		cmds = append(cmds, args)
	}
	if len(cmds) == 0 {
		return nil, fmt.Errorf("perintah kosong")
	}
	if len(cmds) > MaxRedisCommands {
		return nil, fmt.Errorf("terlalu banyak perintah (maks %d per eksekusi)", MaxRedisCommands)
	}
	return cmds, nil
}

// MaxRedisCommands adalah jumlah perintah maksimum per eksekusi konsol.
const MaxRedisCommands = 50

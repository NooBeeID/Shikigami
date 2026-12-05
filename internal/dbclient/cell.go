package dbclient

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// budget membatasi total ukuran sel dalam satu hasil.
type budget struct{ left int }

func newBudget() *budget { return &budget{left: MaxResultBytes} }

func (b *budget) exhausted() bool { return b.left <= 0 }

func (b *budget) take(n int) { b.left -= n }

// clipString memotong s di batas rune dan menambah penanda; mengembalikan apakah terpotong.
func clipString(s string, max int) (string, bool) {
	if len(s) <= max {
		return s, false
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + TruncMarker, true
}

// bytesToCell mengubah []byte: UTF-8 valid menjadi string, selainnya hex "\x...".
func bytesToCell(b []byte) string {
	if b == nil {
		return ""
	}
	if utf8.Valid(b) {
		return string(b)
	}
	n := len(b)
	if n > MaxCellBytes/2 {
		return `\x` + hex.EncodeToString(b[:MaxCellBytes/2]) + TruncMarker
	}
	return `\x` + hex.EncodeToString(b)
}

// normalizeCell memetakan nilai driver ke nilai yang aman di-JSON-kan.
// nil tetap nil (NULL). Bilangan bulat di luar rentang aman JS menjadi string.
func normalizeCell(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case bool, string:
		return x
	case int:
		return safeInt(int64(x))
	case int8:
		return int64(x)
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	case int64:
		return safeInt(x)
	case uint:
		return safeUint(uint64(x))
	case uint8:
		return int64(x)
	case uint16:
		return int64(x)
	case uint32:
		return int64(x)
	case uint64:
		return safeUint(x)
	case float32:
		return safeFloat(float64(x))
	case float64:
		return safeFloat(x)
	case []byte:
		return bytesToCell(x)
	case time.Time:
		return x.Format(time.RFC3339Nano)
	case json.RawMessage:
		return string(x)
	case [16]byte:
		h := hex.EncodeToString(x[:])
		return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
	case fmt.Stringer:
		return x.String()
	}
	if b, err := json.Marshal(v); err == nil {
		return string(b)
	}
	return fmt.Sprint(v)
}

const maxSafeInt = 1<<53 - 1

func safeInt(i int64) any {
	if i > maxSafeInt || i < -maxSafeInt {
		return fmt.Sprint(i)
	}
	return i
}

func safeUint(u uint64) any {
	if u > maxSafeInt {
		return fmt.Sprint(u)
	}
	return int64(u)
}

func safeFloat(f float64) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Sprint(f)
	}
	return f
}

// cellSize memperkirakan ukuran serialisasi sel untuk anggaran.
func cellSize(v any) int {
	switch x := v.(type) {
	case nil:
		return 4
	case string:
		return len(x) + 2
	default:
		return 12
	}
}

// capCell memotong sel string yang terlalu panjang; mengembalikan sel, ukuran, dan flag.
func capCell(v any) (any, int, bool) {
	if s, ok := v.(string); ok {
		if out, cut := clipString(s, MaxCellBytes); cut {
			return out, len(out) + 2, true
		}
	}
	return v, cellSize(v), false
}

// sqlWords membantu pencocokan kata kunci tanpa membedakan huruf.
func firstWord(s string) string {
	s = strings.TrimLeft(s, " \t\r\n(")
	end := 0
	for end < len(s) {
		c := s[end]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' {
			end++
			continue
		}
		break
	}
	return strings.ToUpper(s[:end])
}

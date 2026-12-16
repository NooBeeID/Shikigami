package dbclient

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
)

// cellConv mengubah nilai mentah driver (hasil Scan ke any, tidak nil) menjadi nilai sel
// yang aman di-JSON-kan. typ adalah nama tipe kolom dari driver (huruf besar).
type cellConv func(typ string, v any) any

// scanSQLRows membaca hasil database/sql ke Result dengan batas baris dan ukuran
// respons. abort dipanggil (bila tidak nil) saat batas tercapai di mode read-only,
// supaya server berhenti mengirim sisa baris; di mode tulis sisa baris dikuras.
func scanSQLRows(rows *sql.Rows, limit int, readOnly bool, abort func(), conv cellConv) (*Result, error) {
	cts, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(cts) == 0 {
		return &Result{Kind: "status", Message: "OK"}, nil
	}
	res := &Result{Kind: "table", Columns: make([]Column, len(cts)), Rows: [][]any{}}
	types := make([]string, len(cts))
	for i, ct := range cts {
		types[i] = strings.ToUpper(ct.DatabaseTypeName())
		res.Columns[i] = Column{Name: ct.Name(), Type: strings.ToLower(types[i])}
	}
	vals := make([]any, len(cts))
	dest := make([]any, len(cts))
	for i := range vals {
		dest[i] = &vals[i]
	}
	bud := newBudget()
	capped := false
	for rows.Next() {
		if capped {
			continue
		}
		if len(res.Rows) >= limit || bud.exhausted() {
			capped = true
			res.Truncated = true
			res.TruncReason = fmt.Sprintf("hasil dipotong pada %d baris", len(res.Rows))
			if bud.exhausted() {
				res.TruncReason = "hasil dipotong: melewati batas ukuran respons"
			}
			if readOnly {
				if abort != nil {
					abort()
				}
				break
			}
			continue
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := make([]any, len(vals))
		for i, v := range vals {
			if v == nil {
				row[i] = nil
				continue
			}
			cell, sz, cut := capCell(conv(types[i], v))
			if cut {
				res.Truncated = true
				res.TruncReason = "sebagian sel panjang dipotong"
			}
			bud.take(sz)
			row[i] = cell
		}
		res.Rows = append(res.Rows, row)
	}
	if err := rows.Err(); err != nil && !(capped && readOnly) {
		return nil, err
	}
	res.RowCount = len(res.Rows)
	return res, nil
}

// hexCell menampilkan data biner sebagai "\x..." (dipotong bila panjang).
func hexCell(b []byte) string {
	if len(b) > MaxCellBytes/2 {
		return `\x` + hex.EncodeToString(b[:MaxCellBytes/2]) + TruncMarker
	}
	return `\x` + hex.EncodeToString(b)
}

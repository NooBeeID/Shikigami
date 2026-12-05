package dbclient

import (
	"fmt"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// mongoJSTokens menjalankan JavaScript di server (rawan DoS); ditolak di mode read-only.
var mongoJSTokens = setOf("$where", "$function", "$accumulator")

// Tahap pipeline yang menulis; ditolak di mode read-only.
var mongoWriteStages = setOf("$out", "$merge")

// parseExtJSONDoc membaca dokumen Extended JSON (mis. {"_id": {"$oid": "..."}}).
// Teks kosong memberi dokumen kosong. Urutan kunci dipertahankan (penting untuk sort).
func parseExtJSONDoc(s, what string) (bson.D, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return bson.D{}, nil
	}
	var d bson.D
	if err := bson.UnmarshalExtJSON([]byte(s), false, &d); err != nil {
		return nil, fmt.Errorf("%s bukan JSON dokumen yang valid: %v", what, err)
	}
	return d, nil
}

// parseExtJSONPipeline membaca array tahap agregasi.
func parseExtJSONPipeline(s string) ([]bson.D, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("pipeline kosong")
	}
	if !strings.HasPrefix(s, "[") {
		return nil, fmt.Errorf("pipeline harus berupa array JSON, mis. [{\"$match\": {}}]")
	}
	var w struct {
		P []bson.D `bson:"p"`
	}
	if err := bson.UnmarshalExtJSON([]byte(`{"p":`+s+`}`), false, &w); err != nil {
		return nil, fmt.Errorf("pipeline bukan JSON yang valid: %v", err)
	}
	if len(w.P) == 0 {
		return nil, fmt.Errorf("pipeline kosong")
	}
	return w.P, nil
}

// checkMongoJS menolak operator JavaScript (rekursif) pada nilai bson.
func checkMongoJS(v any) error {
	switch x := v.(type) {
	case bson.D:
		for _, e := range x {
			if mongoJSTokens[e.Key] {
				return fmt.Errorf("mode read-only: operator %s (JavaScript di server) ditolak", e.Key)
			}
			if err := checkMongoJS(e.Value); err != nil {
				return err
			}
		}
	case bson.A:
		for _, e := range x {
			if err := checkMongoJS(e); err != nil {
				return err
			}
		}
	case []bson.D:
		for _, e := range x {
			if err := checkMongoJS(e); err != nil {
				return err
			}
		}
	case bson.M:
		for k, e := range x {
			if mongoJSTokens[k] {
				return fmt.Errorf("mode read-only: operator %s (JavaScript di server) ditolak", k)
			}
			if err := checkMongoJS(e); err != nil {
				return err
			}
		}
	}
	return nil
}

// CheckMongoPipeline memvalidasi pipeline untuk mode read-only.
func CheckMongoPipeline(p []bson.D, readOnly bool) error {
	for i, st := range p {
		if len(st) != 1 {
			return fmt.Errorf("tahap %d harus berisi tepat satu operator", i+1)
		}
		if readOnly && mongoWriteStages[st[0].Key] {
			return fmt.Errorf("mode read-only: tahap %s ditolak. Matikan read-only di pengaturan koneksi bila memang perlu", st[0].Key)
		}
	}
	if readOnly {
		return checkMongoJS(p)
	}
	return nil
}

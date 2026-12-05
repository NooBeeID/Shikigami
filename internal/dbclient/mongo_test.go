package dbclient

import (
	"strings"
	"testing"
)

func TestMongoParse(t *testing.T) {
	d, err := parseExtJSONDoc(`{"_id": {"$oid": "507f1f77bcf86cd799439011"}, "n": {"$gt": 3}}`, "filter")
	if err != nil || len(d) != 2 || d[0].Key != "_id" {
		t.Fatalf("d=%v err=%v", d, err)
	}
	if d, err := parseExtJSONDoc("  ", "filter"); err != nil || len(d) != 0 {
		t.Fatalf("kosong: %v %v", d, err)
	}
	if _, err := parseExtJSONDoc(`{oops`, "filter"); err == nil || !strings.Contains(err.Error(), "filter") {
		t.Fatalf("JSON rusak harus galat: %v", err)
	}
	// urutan kunci sort dipertahankan
	s, _ := parseExtJSONDoc(`{"b": 1, "a": -1, "c": 1}`, "sort")
	if s[0].Key != "b" || s[1].Key != "a" || s[2].Key != "c" {
		t.Fatalf("urutan: %v", s)
	}
}

func TestMongoReadOnlyGuard(t *testing.T) {
	p, err := parseExtJSONPipeline(`[{"$match": {"a": 1}}, {"$group": {"_id": "$b", "n": {"$sum": 1}}}]`)
	if err != nil || CheckMongoPipeline(p, true) != nil {
		t.Fatalf("pipeline baca harus lolos: %v", err)
	}
	for _, src := range []string{
		`[{"$match": {}}, {"$out": "x"}]`,
		`[{"$merge": {"into": "x"}}]`,
		`[{"$match": {"$where": "sleep(1000)"}}]`,
		`[{"$addFields": {"f": {"$function": {"body": "x", "args": [], "lang": "js"}}}}]`,
		`[{"$group": {"_id": 1, "a": {"$accumulator": {}}}}]`,
		`[{"$lookup": {"from": "c", "pipeline": [{"$match": {"$where": "1"}}], "as": "z"}}]`,
	} {
		p, err := parseExtJSONPipeline(src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if CheckMongoPipeline(p, true) == nil {
			t.Errorf("%s harus ditolak di read-only", src)
		}
	}
	// $out lolos hanya bila read-only mati
	p, _ = parseExtJSONPipeline(`[{"$out": "x"}]`)
	if CheckMongoPipeline(p, false) != nil {
		t.Error("$out harus boleh bila read-only mati")
	}
	f, _ := parseExtJSONDoc(`{"$or": [{"$where": "1"}]}`, "filter")
	if checkMongoJS(f) == nil {
		t.Error("$where di filter harus ditolak")
	}
	if _, err := parseExtJSONPipeline(`{"$match": {}}`); err == nil {
		t.Error("pipeline non-array harus ditolak")
	}
	if _, err := parseExtJSONPipeline(`[]`); err == nil {
		t.Error("pipeline kosong harus ditolak")
	}
}

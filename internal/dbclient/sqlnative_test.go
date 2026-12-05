package dbclient

import "testing"

func TestNativeConversions(t *testing.T) {
	if v := pgNative(16, "t"); v != true {
		t.Errorf("bool: %v", v)
	}
	if v := pgNative(23, "42"); v != int64(42) {
		t.Errorf("int4: %v", v)
	}
	if v := pgNative(20, "9223372036854775807"); v != "9223372036854775807" {
		t.Errorf("int8 besar harus string: %v", v)
	}
	if v := pgNative(1700, "1.50"); v != "1.50" {
		t.Errorf("numeric tetap string: %v", v)
	}
	if v := pgNative(25, ""); v != "" {
		t.Errorf("string kosong: %v", v)
	}
	if v := myNative("INT", []byte("-7")); v != int64(-7) {
		t.Errorf("mysql int: %v", v)
	}
	if v := myNative("UNSIGNED BIGINT", []byte("18446744073709551615")); v != "18446744073709551615" {
		t.Errorf("mysql ubigint: %v", v)
	}
	if v := myNative("DECIMAL", []byte("3.10")); v != "3.10" {
		t.Errorf("decimal: %v", v)
	}
	if v := myNative("BLOB", []byte{0xff}); v != `\xff` {
		t.Errorf("blob: %v", v)
	}
	if v := myNative("VARCHAR", []byte{}); v != "" {
		t.Errorf("varchar kosong: %v", v)
	}
}

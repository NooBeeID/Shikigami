package provider

import (
	"reflect"
	"testing"
)

func TestWithSessionFlag(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		id     string
		resume bool
		want   []string
	}{
		{"kosong", []string{"a"}, "", false, []string{"a"}},
		{"baru", nil, "u1", false, []string{"--session-id", "u1"}},
		{"resume", nil, "u1", true, []string{"--resume", "u1"}},
		{"args menang", []string{"--resume", "x"}, "u1", true, []string{"--resume", "x"}},
	}
	for _, c := range cases {
		if got := withSessionFlag(c.args, c.id, c.resume); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

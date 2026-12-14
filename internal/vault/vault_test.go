package vault

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const testWS = "01TESTWORKSPACE00000000000"
const secretVal = "s3cr3t-PASSWORD-value-123"

func testSealers(t *testing.T) map[string]Sealer {
	t.Helper()
	key, _ := newMasterKey()
	a, err := newAESSealer(key, "aes-gcm-test", true)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPlatformSealer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return map[string]Sealer{"aes": a, "platform": p}
}

func TestSealerRoundtripAndTamper(t *testing.T) {
	for name, s := range testSealers(t) {
		t.Run(name, func(t *testing.T) {
			aad := []byte("ws|id|value")
			sealed, err := s.Seal([]byte(secretVal), aad)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(sealed, []byte(secretVal)) {
				t.Fatal("ciphertext memuat plaintext")
			}
			got, err := s.Open(sealed, aad)
			if err != nil || string(got) != secretVal {
				t.Fatalf("roundtrip gagal: %v %q", err, got)
			}
			if _, err := s.Open(sealed, []byte("ws|other|value")); err == nil {
				t.Fatal("AAD berbeda harus gagal")
			}
			bad := append([]byte(nil), sealed...)
			bad[len(bad)-1] ^= 0xff
			if _, err := s.Open(bad, aad); err == nil {
				t.Fatal("data diubah harus gagal")
			}
			if _, err := s.Open([]byte{9, 9}, aad); err == nil {
				t.Fatal("format salah harus gagal")
			}
			if e := func() string { _, err := s.Open(bad, aad); return err.Error() }(); strings.Contains(e, secretVal) {
				t.Fatal("galat memuat nilai")
			}
		})
	}
}

func newTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	key, _ := newMasterKey()
	s, _ := newAESSealer(key, "aes-gcm-test", true)
	return NewManager(dir, s, nil), dir
}

func mustUpsert(t *testing.T, m *Manager, in Input) View {
	t.Helper()
	v, err := m.Upsert(testWS, in)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestStoreCRUDViewHasNoValue(t *testing.T) {
	m, dir := newTestManager(t)
	m.Approver.Timeout = 30 * time.Millisecond
	v := mustUpsert(t, m, Input{Name: "Prod-DB", Description: "db prod", Kind: KindPassword,
		Fields: map[string]string{"user": "admin", "pass": secretVal}})
	if v.Name != "prod-db" || len(v.Fields) != 2 {
		t.Fatalf("view: %+v", v)
	}
	for _, f := range v.Fields {
		if !f.HasValue {
			t.Fatalf("field %s harus HasValue", f.Name)
		}
	}
	l, _ := m.List(testWS)
	b, _ := json.Marshal(l)
	if strings.Contains(string(b), secretVal) || strings.Contains(string(b), "admin") {
		t.Fatalf("View memuat nilai: %s", b)
	}
	// berkas disk tidak memuat plaintext
	raw, err := os.ReadFile(filepath.Join(dir, "vault", testWS+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secretVal) || strings.Contains(string(raw), base64.StdEncoding.EncodeToString([]byte(secretVal))) {
		t.Fatal("berkas disk memuat nilai")
	}
	// update: nilai kosong = tidak diubah
	mustUpsert(t, m, Input{ID: v.ID, Name: "prod-db", Description: "baru", Fields: map[string]string{"pass": ""}})
	got, err := m.Get(context.Background(), testWS, "s1", "prod-db", "pass")
	_ = got
	if err == nil {
		// RequireConfirm default true & tanpa UI -> harus timeout/tolak
		t.Fatal("default RequireConfirm: seharusnya butuh persetujuan")
	}
	// duplikat nama
	if _, err := m.Upsert(testWS, Input{Name: "PROD-DB"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplikat nama harus ditolak: %v", err)
	}
	// nama tak valid
	if _, err := m.Upsert(testWS, Input{Name: "../etc"}); !errors.Is(err, ErrInvalid) {
		t.Fatal("nama tak valid harus ditolak")
	}
	// workspace ID traversal
	if _, err := m.List("../x"); !errors.Is(err, ErrInvalid) {
		t.Fatal("workspaceId tak valid harus ditolak")
	}
	if err := m.Delete(testWS, v.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := m.List(testWS); len(l) != 0 {
		t.Fatal("harus kosong")
	}
}

func TestGetNoConfirmAndAliasAndAAD(t *testing.T) {
	m, dir := newTestManager(t)
	f := false
	mustUpsert(t, m, Input{Name: "api", Kind: KindToken, RequireConfirm: &f, Fields: map[string]string{"value": secretVal}})
	for _, ref := range []string{"api", "@Vault/api", "Kekkai/API", "@kekkai/api"} {
		v, err := m.Get(context.Background(), testWS, "s1", ref, "")
		if err != nil || v != secretVal {
			t.Fatalf("ref %q: %v %q", ref, err, v)
		}
	}
	if _, err := m.Get(context.Background(), testWS, "s1", "nope", ""); !errors.Is(err, ErrNotFound) {
		t.Fatal("harus not found")
	}
	// tukar blob antar entry -> AAD menggagalkan
	mustUpsert(t, m, Input{Name: "other", RequireConfirm: &f, Fields: map[string]string{"value": "zzzzzzzz"}})
	p := filepath.Join(dir, "vault", testWS+".json")
	raw, _ := os.ReadFile(p)
	var st fileState
	_ = json.Unmarshal(raw, &st)
	st.Entries[1].Fields["value"] = st.Entries[0].Fields["value"]
	nb, _ := json.Marshal(st)
	_ = os.WriteFile(p, nb, 0o600)
	if _, err := m.Get(context.Background(), testWS, "s1", "other", ""); err == nil {
		t.Fatal("blob tertukar harus gagal didekripsi")
	}
	// workspace lain tidak melihat entry
	if _, err := m.Get(context.Background(), "01OTHERWORKSPACE", "s1", "api", ""); !errors.Is(err, ErrNotFound) {
		t.Fatal("workspace lain tidak boleh melihat entry")
	}
}

func TestApproval(t *testing.T) {
	var mu sync.Mutex
	var topics []string
	dir := t.TempDir()
	key, _ := newMasterKey()
	s, _ := newAESSealer(key, "x", true)
	var m *Manager
	m = NewManager(dir, s, func(topic string, payload any) {
		mu.Lock()
		topics = append(topics, topic)
		mu.Unlock()
		if topic == "vault.approval.requested" {
			go func() {
				time.Sleep(20 * time.Millisecond)
				for _, r := range m.Approver.Pending() {
					_ = m.Approver.Respond(r.ID, r.Entry == "ok")
				}
			}()
		}
	})
	mustUpsert(t, m, Input{Name: "ok", Fields: map[string]string{"value": secretVal}})
	mustUpsert(t, m, Input{Name: "no", Fields: map[string]string{"value": secretVal}})
	if v, err := m.Get(context.Background(), testWS, "s1", "ok", ""); err != nil || v != secretVal {
		t.Fatalf("disetujui harus lolos: %v", err)
	}
	if _, err := m.Get(context.Background(), testWS, "s1", "no", ""); !errors.Is(err, ErrDenied) {
		t.Fatalf("ditolak harus ErrDenied: %v", err)
	}
	// timeout
	m.Approver = NewApprover(nil)
	m.Approver.Timeout = 30 * time.Millisecond
	if _, err := m.Get(context.Background(), testWS, "s1", "ok", ""); !errors.Is(err, ErrDenied) {
		t.Fatal("timeout harus menolak")
	}
}

func TestScrubVariants(t *testing.T) {
	v := `p@ss w/rd"x'y`
	sc := NewScrubber(map[string]string{"k": v, "short": "ab"})
	for _, variant := range variants(v) {
		if len(variant) < minScrubLen {
			continue
		}
		out := sc.Scrub("pre " + variant + " post")
		if strings.Contains(out, variant) || !strings.Contains(out, "«vault:k»") {
			t.Fatalf("varian lolos: %q -> %q", variant, out)
		}
	}
	if sc.Scrub("ab cd ab") != "ab cd ab" {
		t.Fatal("nilai pendek tidak boleh di-scrub")
	}
	ml := NewScrubber(map[string]string{"pem": "-----BEGIN KEY-----\nAAAABBBBCCCC\n-----END KEY-----"})
	if out := ml.Scrub("x AAAABBBBCCCC y"); strings.Contains(out, "AAAABBBBCCCC") {
		t.Fatal("baris nilai multibaris harus di-scrub")
	}
}

func echoEnv(name string) string {
	if runtime.GOOS == "windows" {
		return "Write-Output $env:" + name
	}
	return "echo $" + name
}

func TestRunInjectsAndScrubs(t *testing.T) {
	m, _ := newTestManager(t)
	f := false
	mustUpsert(t, m, Input{Name: "svc", RequireConfirm: &f, Fields: map[string]string{"value": secretVal, "user": "bob-the-user"}})
	res, err := m.Run(context.Background(), testWS, "s1", RunRequest{
		Command: echoEnv("MY_SECRET"), Env: map[string]string{"MY_SECRET": "@Vault/svc"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Output, secretVal) || !strings.Contains(res.Output, "«vault:svc»") {
		t.Fatalf("output tidak ter-scrub: %q", res.Output)
	}
	// field lain milik entry yang dipakai juga di-scrub
	res, err = m.Run(context.Background(), testWS, "s1", RunRequest{
		Command: echoEnv("MY_SECRET") + "; " + echoEnv("U"), Env: map[string]string{"MY_SECRET": "svc", "U": "svc.user"}})
	if err != nil || strings.Contains(res.Output, "bob-the-user") || strings.Contains(res.Output, secretVal) {
		t.Fatalf("scrub field: %v %q", err, res.Output)
	}
	if _, err := m.Run(context.Background(), testWS, "s1", RunRequest{Command: "echo hi", Env: map[string]string{"A": "tidakada"}}); !errors.Is(err, ErrNotFound) {
		t.Fatal("entry tak dikenal harus galat")
	}
	if _, err := m.Run(context.Background(), testWS, "s1", RunRequest{Command: "echo", Env: map[string]string{"A-B": "svc"}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("nama env tak valid harus ditolak")
	}
	// audit tidak memuat nilai
	ab, _ := json.Marshal(m.Audit(testWS, 100))
	if strings.Contains(string(ab), secretVal) || !strings.Contains(string(ab), `"action":"run"`) {
		t.Fatalf("audit: %s", ab)
	}
}

func TestRunTimeoutAndCap(t *testing.T) {
	m, _ := newTestManager(t)
	sleep := "sleep 5"
	if runtime.GOOS == "windows" {
		sleep = "Start-Sleep -Seconds 5"
	}
	res, err := m.Run(context.Background(), testWS, "s1", RunRequest{Command: sleep, Timeout: 300 * time.Millisecond})
	if err != nil || !res.TimedOut {
		t.Fatalf("harus timeout: %v %+v", err, res)
	}
	big := "yes aaaaaaaaaaaaaaaaaaaa | head -c 300000"
	if runtime.GOOS == "windows" {
		big = "'a' * 300000"
	}
	res, err = m.Run(context.Background(), testWS, "s1", RunRequest{Command: big})
	if err != nil || len(res.Output) > maxOutput || !res.Truncated {
		t.Fatalf("output harus dipotong: %v len=%d trunc=%v", err, len(res.Output), res.Truncated)
	}
}

func TestRunApprovalWhenConfirmRun(t *testing.T) {
	m, _ := newTestManager(t)
	f, tr := false, true
	mustUpsert(t, m, Input{Name: "danger", RequireConfirm: &f, ConfirmRun: &tr, Fields: map[string]string{"value": secretVal}})
	m.Approver.Timeout = 30 * time.Millisecond
	if _, err := m.Run(context.Background(), testWS, "s1", RunRequest{Command: "echo", Env: map[string]string{"X": "danger"}}); !errors.Is(err, ErrDenied) {
		t.Fatalf("ConfirmRun tanpa persetujuan harus ditolak: %v", err)
	}
}

func TestFileKeySealer(t *testing.T) {
	p := filepath.Join(t.TempDir(), "v", ".mk")
	s1, err := newFileKeySealer(p)
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := s1.Seal([]byte("abc"), nil)
	s2, err := newFileKeySealer(p) // kunci dimuat ulang
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s2.Open(sealed, nil); err != nil || string(got) != "abc" {
		t.Fatal("kunci harus persisten")
	}
	if s1.Strong() {
		t.Fatal("file key harus ditandai lemah")
	}
}

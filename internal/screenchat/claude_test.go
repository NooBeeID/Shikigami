package screenchat

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestClaudeArgs(t *testing.T) {
	args := claudeArgs("sonnet", "")
	for _, want := range []string{"-p", "--input-format", "--output-format", "stream-json", "--verbose", "--include-partial-messages", "--strict-mcp-config", "--model", "sonnet", `{"disableAllHooks":true}`} {
		if !slices.Contains(args, want) {
			t.Errorf("args tidak memuat %q: %q", want, args)
		}
	}
	i := slices.Index(args, "--tools")
	if i < 0 || i+1 >= len(args) || args[i+1] != "" {
		t.Errorf(`--tools harus diikuti "": %q`, args)
	}
	i = slices.Index(args, "--system-prompt")
	if i < 0 || i+1 >= len(args) || args[i+1] == "" || strings.ContainsAny(args[i+1], "\r\n") {
		t.Errorf("--system-prompt harus ada dan satu baris: %q", args)
	}
	if slices.Contains(args, "--resume") {
		t.Errorf("percakapan baru tidak boleh --resume: %q", args)
	}
	if slices.Contains(args, "--dangerously-skip-permissions") {
		t.Errorf("dilarang skip permissions")
	}
	res := claudeArgs("sonnet", "abc")
	i = slices.Index(res, "--resume")
	if i < 0 || res[i+1] != "abc" {
		t.Errorf("--resume abc hilang: %q", res)
	}
}

func TestUserLine(t *testing.T) {
	for _, tc := range []struct {
		image string
		types []string
	}{{"QUJD", []string{"image", "text"}}, {"", []string{"text"}}} {
		line, err := userLine("apa ini?\nbaris dua", tc.image)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(line), "\n") != 1 || line[len(line)-1] != '\n' {
			t.Fatalf("harus tepat satu baris: %q", line)
		}
		var msg struct {
			Type    string
			Message struct {
				Role    string
				Content []struct {
					Type   string
					Text   string
					Source struct {
						Type      string
						MediaType string `json:"media_type"`
						Data      string
					}
				}
			}
		}
		if err := json.Unmarshal(line, &msg); err != nil {
			t.Fatal(err)
		}
		var types []string
		for _, c := range msg.Message.Content {
			types = append(types, c.Type)
		}
		if msg.Type != "user" || msg.Message.Role != "user" || !slices.Equal(types, tc.types) {
			t.Errorf("image=%q: %s", tc.image, line)
		}
		if tc.image != "" {
			src := msg.Message.Content[0].Source
			if src.Type != "base64" || src.MediaType != "image/jpeg" || src.Data != tc.image {
				t.Errorf("sumber gambar salah: %+v", src)
			}
		}
	}
}

func TestParseStream(t *testing.T) {
	f, err := os.Open("testdata/stream.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	var deltas strings.Builder
	var session, final string
	done := false
	for sc.Scan() {
		ev, ok := parseLine(sc.Bytes())
		if !ok {
			continue
		}
		if ev.SessionID != "" {
			session = ev.SessionID
		}
		deltas.WriteString(ev.Delta)
		if ev.Done {
			done, final = true, ev.Final
		}
	}
	if session == "" || !done || final == "" || deltas.String() != final {
		t.Fatalf("session=%q done=%v delta=%q final=%q", session, done, deltas.String(), final)
	}
}

func TestParseError(t *testing.T) {
	ev, ok := parseLine([]byte(`{"type":"result","subtype":"success","is_error":true,"result":"Not logged in","session_id":"x"}`))
	if !ok || !ev.Done || ev.Err != "Not logged in" || ev.Final != "" {
		t.Fatalf("%v %+v", ok, ev)
	}
}

func TestParseGarbage(t *testing.T) {
	if _, ok := parseLine([]byte("bukan json")); ok {
		t.Fatal("baris bukan JSON harus ditolak")
	}
}

// Bentuk asli keluaran CLI 2.1.358 untuk --resume sesi yang tidak ada (dipangkas).
func TestParseErrorsArray(t *testing.T) {
	ev, ok := parseLine([]byte(`{"type":"result","subtype":"error_during_execution","is_error":true,"session_id":"x","errors":["No conversation found with session ID: x"]}`))
	if !ok || !ev.Done || ev.Err != "No conversation found with session ID: x" {
		t.Fatalf("%v %+v", ok, ev)
	}
}

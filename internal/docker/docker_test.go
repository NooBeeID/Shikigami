package docker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeRunner memalsukan Docker CLI.
type fakeRunner struct {
	mu       sync.Mutex
	calls    [][]string
	runOut   []byte
	runErr   error
	streamFn func(ctx context.Context, args []string, onLine func(string)) error
}

func (f *fakeRunner) Run(ctx context.Context, args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, args)
	f.mu.Unlock()
	return f.runOut, f.runErr
}

func (f *fakeRunner) Stream(ctx context.Context, args []string, onLine func(string)) error {
	f.mu.Lock()
	f.calls = append(f.calls, args)
	f.mu.Unlock()
	return f.streamFn(ctx, args, onLine)
}

type pubCapture struct {
	mu sync.Mutex
	ev []LogEvent
}

func (p *pubCapture) Publish(topic string, payload any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ev = append(p.ev, payload.(LogEvent))
}

func (p *pubCapture) snapshot() []LogEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]LogEvent(nil), p.ev...)
}

func wantCode(t *testing.T, err error, code ErrorCode) {
	t.Helper()
	e, ok := AsError(err)
	if !ok || e.Code != code {
		t.Fatalf("galat = %v, ingin kode %s", err, code)
	}
}

func TestValidateRef(t *testing.T) {
	for _, ok := range []string{"web", "a1b2c3d4e5f6", "my_app-1.x", strings.Repeat("a", 64)} {
		if err := ValidateRef(ok); err != nil {
			t.Errorf("%q harus valid: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-f", "--all", "-", "a b", "a;b", "a/b", "$(x)", "a\nb", ".x", "_x", strings.Repeat("a", 129)} {
		wantCode(t, ValidateRef(bad), CodeInvalid)
	}
}

func TestParsePS(t *testing.T) {
	in := `{"ID":"abc123","Names":"web","Image":"nginx:1","Command":"\"/docker-entrypoint.…\"","State":"running","Status":"Up 3 hours","Ports":"0.0.0.0:8080->80/tcp, [::]:8080->80/tcp, 443/tcp","CreatedAt":"2024-05-01 10:00:00 +0700 WIB","RunningFor":"3 hours ago"}

{"ID":"def456","Names":"db,other/db","Image":"postgres","Command":"\"x\"","State":"Exited","Status":"Exited (0) 1 day ago","Ports":"","CreatedAt":"garbled","RunningFor":"1 day ago"}
`
	cs, err := parsePS([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 {
		t.Fatalf("jumlah = %d", len(cs))
	}
	if cs[0].Name != "web" || cs[0].State != "running" || len(cs[0].Ports) != 2 {
		t.Fatalf("baris 0: %+v", cs[0])
	}
	if cs[0].CreatedAt != time.Date(2024, 5, 1, 3, 0, 0, 0, time.UTC).Unix() {
		t.Fatalf("createdAt = %d", cs[0].CreatedAt)
	}
	if cs[1].Name != "db" || cs[1].State != "exited" || cs[1].CreatedAt != 0 || cs[1].Ports == nil || len(cs[1].Ports) != 0 {
		t.Fatalf("baris 1: %+v", cs[1])
	}
	if _, err := parsePS([]byte("bukan json")); err == nil {
		t.Fatal("harus galat")
	}
}

func TestParseInspect(t *testing.T) {
	in := `[{"Id":"full","Name":"/web","Created":"2024-05-01T03:00:00Z","Path":"nginx","Args":["-g","daemon off;"],"Image":"sha256:aaa",
"State":{"Status":"running","Running":true,"StartedAt":"2024-05-01T03:00:01Z","FinishedAt":"0001-01-01T00:00:00Z","Health":{"Status":"healthy"}},
"RestartCount":2,"HostConfig":{"Memory":1048576,"NanoCpus":500000000,"RestartPolicy":{"Name":"on-failure","MaximumRetryCount":3}},
"Config":{"Image":"nginx:1","Env":["A=1"],"Labels":{"k":"v"}},
"Mounts":[{"Type":"volume","Name":"v","Source":"/var/lib/v","Destination":"/data","Mode":"z","RW":true}],
"NetworkSettings":{"Ports":{"80/tcp":[{"HostIp":"0.0.0.0","HostPort":"8080"}],"443/tcp":null},"Networks":{"bridge":{"IPAddress":"172.17.0.2","Gateway":"172.17.0.1","MacAddress":"aa","Aliases":null}}}}]`
	d, err := parseInspect([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "web" || d.Image != "nginx:1" || d.Command != "nginx -g daemon off;" || d.FinishedAt != "" || d.Health != "healthy" {
		t.Fatalf("detail: %+v", d)
	}
	if d.RestartPolicy != "on-failure:3" || d.MemoryLimit != 1048576 || len(d.Ports) != 2 || d.Ports[0].Container != "443/tcp" || d.Ports[1].HostPort != "8080" {
		t.Fatalf("detail: %+v", d)
	}
	if len(d.Mounts) != 1 || len(d.Networks) != 1 || d.Networks[0].IP != "172.17.0.2" || d.Labels["k"] != "v" {
		t.Fatalf("detail: %+v", d)
	}
	_, err = parseInspect([]byte("[]"))
	wantCode(t, err, CodeNotFound)
	_, err = parseInspect([]byte("{"))
	wantCode(t, err, CodeCLI)
}

func TestParseStats(t *testing.T) {
	s, err := parseStats([]byte(`{"CPUPerc":"0.5%","MemUsage":"1MiB / 2GiB","MemPerc":"0.05%","NetIO":"1kB / 2kB","BlockIO":"0B / 0B","PIDs":"3"}` + "\n"))
	if err != nil || s.CPU != "0.5%" || s.PIDs != "3" {
		t.Fatalf("%+v %v", s, err)
	}
	if _, err := parseStats([]byte("")); err == nil {
		t.Fatal("harus galat")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		expect ErrorCode
	}{
		{"cli hilang", &runError{err: exec.ErrNotFound}, CodeCLIMissing},
		{"cli hilang langsung", fmt.Errorf("x: %w", exec.ErrNotFound), CodeCLIMissing},
		{"daemon windows", &runError{stderr: "failed to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine; check if the path is correct and if the daemon is running: open //./pipe/dockerDesktopLinuxEngine: The system cannot find the file specified.", err: errors.New("exit status 1")}, CodeDaemonDown},
		{"daemon linux", &runError{stderr: "Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?", err: errors.New("exit status 1")}, CodeDaemonDown},
		{"izin linux", &runError{stderr: "permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock", err: errors.New("exit status 1")}, CodePermission},
		{"tidak ada", &runError{stderr: "Error response from daemon: No such container: zzz", err: errors.New("exit status 1")}, CodeNotFound},
		{"timeout", &runError{err: context.DeadlineExceeded}, CodeTimeout},
		{"timeout langsung", context.DeadlineExceeded, CodeTimeout},
		{"lain", &runError{stderr: "Error response from daemon: boom", err: errors.New("exit status 1")}, CodeCLI},
	}
	for _, c := range cases {
		e, ok := AsError(classify(c.err))
		if !ok || e.Code != c.expect {
			t.Errorf("%s: %v, ingin %s", c.name, e, c.expect)
		}
	}
	e, _ := AsError(classify(&runError{stderr: "Error response from daemon: boom", err: errors.New("x")}))
	if !strings.Contains(e.Message, "boom") {
		t.Errorf("pesan harus memuat detail: %q", e.Message)
	}
}

func TestServiceList(t *testing.T) {
	f := &fakeRunner{runOut: []byte(`{"ID":"a","Names":"x","State":"running"}`)}
	s := NewService(f)
	cs, err := s.List(context.Background())
	if err != nil || len(cs) != 1 {
		t.Fatalf("%v %v", cs, err)
	}
	if got := strings.Join(f.calls[0], " "); got != "ps -a --format {{json .}}" {
		t.Fatalf("args = %q", got)
	}
	f.runErr = &runError{stderr: "Cannot connect to the Docker daemon", err: errors.New("exit status 1")}
	_, err = s.List(context.Background())
	wantCode(t, err, CodeDaemonDown)
}

func TestServiceRejectsBadRefsAndActions(t *testing.T) {
	f := &fakeRunner{runOut: []byte("[]")}
	s := NewService(f)
	ctx := context.Background()
	wantCode(t, s.Action(ctx, "start", "-v"), CodeInvalid)
	wantCode(t, s.Action(ctx, "rm", "web"), CodeInvalid)
	wantCode(t, s.Action(ctx, "exec", "web"), CodeInvalid)
	wantCode(t, s.Action(ctx, "prune", "web"), CodeInvalid)
	_, err := s.Inspect(ctx, "--help")
	wantCode(t, err, CodeInvalid)
	_, err = s.Logs(ctx, "-f", 10)
	wantCode(t, err, CodeInvalid)
	if len(f.calls) != 0 {
		t.Fatalf("CLI tidak boleh dipanggil: %v", f.calls)
	}
	for _, a := range []string{"start", "stop", "restart"} {
		if err := s.Action(ctx, a, "web"); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.calls) != 3 || strings.Join(f.calls[1], " ") != "stop web" {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestServiceLogsArgs(t *testing.T) {
	f := &fakeRunner{streamFn: func(ctx context.Context, args []string, on func(string)) error {
		on("2024-01-01T00:00:00Z hello")
		return nil
	}}
	s := NewService(f)
	l, err := s.Logs(context.Background(), "web", 0)
	if err != nil || len(l) != 1 {
		t.Fatalf("%v %v", l, err)
	}
	if got := strings.Join(f.calls[0], " "); got != "logs --tail 500 --timestamps web" {
		t.Fatalf("args = %q", got)
	}
	_, _ = s.Logs(context.Background(), "web", 999999)
	if got := strings.Join(f.calls[1], " "); got != "logs --tail 20000 --timestamps web" {
		t.Fatalf("args = %q", got)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("kondisi tidak terpenuhi tepat waktu")
}

func TestStreamsLifecycle(t *testing.T) {
	started := make(chan struct{})
	f := &fakeRunner{streamFn: func(ctx context.Context, args []string, on func(string)) error {
		on("l1")
		on("l2")
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}
	pub := &pubCapture{}
	m := NewStreams(NewService(f), pub)
	if err := m.Start(context.Background(), "abcdef12", "web", 50); err != nil {
		t.Fatal(err)
	}
	<-started
	wantCode(t, m.Start(context.Background(), "abcdef12", "web", 50), CodeInvalid) // duplikat
	wantCode(t, m.Start(context.Background(), "BAD!", "web", 50), CodeInvalid)
	wantCode(t, m.Start(context.Background(), "abcdef99", "-x", 50), CodeInvalid)
	if !m.Touch("abcdef12") || m.Touch("nonexist") {
		t.Fatal("Touch salah")
	}
	if got := strings.Join(f.calls[0], " "); got != "logs --tail 50 --timestamps -f web" {
		t.Fatalf("args = %q", got)
	}
	waitFor(t, func() bool {
		var n int
		for _, e := range pub.snapshot() {
			n += len(e.Lines)
		}
		return n == 2
	})
	m.Stop("abcdef12")
	waitFor(t, func() bool { return m.Active() == 0 })
	evs := pub.snapshot()
	last := evs[len(evs)-1]
	if !last.End || last.Err != nil {
		t.Fatalf("event akhir: %+v", last)
	}
}

func TestStreamsStopsWhenCallerConnectionEnds(t *testing.T) {
	f := &fakeRunner{streamFn: func(ctx context.Context, args []string, on func(string)) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	m := NewStreams(NewService(f), &pubCapture{})
	conn, cancel := context.WithCancel(context.Background())
	if err := m.Start(conn, "abcdef12", "web", 0); err != nil {
		t.Fatal(err)
	}
	if m.Active() != 1 {
		t.Fatal("harus aktif")
	}
	cancel()
	waitFor(t, func() bool { return m.Active() == 0 })
}

func TestStreamsReportsErrorAndLimit(t *testing.T) {
	f := &fakeRunner{streamFn: func(ctx context.Context, args []string, on func(string)) error {
		return &runError{stderr: "Error response from daemon: No such container: web", err: errors.New("exit status 1")}
	}}
	pub := &pubCapture{}
	m := NewStreams(NewService(f), pub)
	if err := m.Start(context.Background(), "abcdef12", "web", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return m.Active() == 0 })
	evs := pub.snapshot()
	last := evs[len(evs)-1]
	if !last.End || last.Err == nil || last.Err.Code != CodeNotFound {
		t.Fatalf("event akhir: %+v", last)
	}

	block := &fakeRunner{streamFn: func(ctx context.Context, args []string, on func(string)) error {
		<-ctx.Done()
		return nil
	}}
	m2 := NewStreams(NewService(block), &pubCapture{})
	conn, cancel := context.WithCancel(context.Background())
	defer cancel()
	for i := 0; i < MaxStreams; i++ {
		if err := m2.Start(conn, fmt.Sprintf("stream%02d", i), "web", 0); err != nil {
			t.Fatal(err)
		}
	}
	wantCode(t, m2.Start(conn, "overflow1", "web", 0), CodeTooManyLogs)
}

func TestReadLinesTruncates(t *testing.T) {
	long := strings.Repeat("x", maxLineLen*3)
	var got []string
	readLines(strings.NewReader("a\n"+long+"\nlast"), func(s string) { got = append(got, s) })
	if len(got) != 3 || got[0] != "a" || got[2] != "last" {
		t.Fatalf("got %d baris", len(got))
	}
	if !strings.HasSuffix(got[1], "[dipotong]") || len(got[1]) > maxLineLen+30 {
		t.Fatalf("baris panjang tidak dipotong: %d", len(got[1]))
	}
}

func TestCLIRunnerMissingBinary(t *testing.T) {
	r := CLIRunner{Bin: "docker-tidak-ada-xyz"}
	_, err := r.Run(context.Background(), "ps")
	wantCode(t, classify(err), CodeCLIMissing)
	err = r.Stream(context.Background(), []string{"logs"}, func(string) {})
	wantCode(t, classify(err), CodeCLIMissing)
}

// Proses pembantu: dipakai TestCLIRunner* lewat os.Args[0].
func TestHelperProcess(t *testing.T) {
	if os.Getenv("DOCKER_TEST_HELPER") != "1" {
		return
	}
	mode := os.Getenv("DOCKER_TEST_MODE")
	switch mode {
	case "lines":
		fmt.Println("out1")
		fmt.Fprintln(os.Stderr, "err1")
		os.Exit(0)
	case "fail":
		fmt.Fprintln(os.Stderr, "Cannot connect to the Docker daemon at unix:///x. Is the docker daemon running?")
		os.Exit(1)
	case "hang":
		fmt.Println("started")
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

func helperRunner(t *testing.T, mode string) CLIRunner {
	t.Helper()
	t.Setenv("DOCKER_TEST_HELPER", "1")
	t.Setenv("DOCKER_TEST_MODE", mode)
	return CLIRunner{Bin: os.Args[0]}
}

func TestCLIRunnerStreamMergesAndClassifies(t *testing.T) {
	r := helperRunner(t, "lines")
	var mu sync.Mutex
	var got []string
	err := r.Stream(context.Background(), []string{"-test.run=TestHelperProcess"}, func(l string) {
		mu.Lock()
		got = append(got, l)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) < 2 {
		t.Fatalf("got = %v", got)
	}

	r = helperRunner(t, "fail")
	err = r.Stream(context.Background(), []string{"-test.run=TestHelperProcess"}, func(string) {})
	wantCode(t, classify(err), CodeDaemonDown)
	_, err = r.Run(context.Background(), "-test.run=TestHelperProcess")
	wantCode(t, classify(err), CodeDaemonDown)
}

func TestCLIRunnerStreamCancelKillsProcess(t *testing.T) {
	r := helperRunner(t, "hang")
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- r.Stream(ctx, []string{"-test.run=TestHelperProcess"}, func(l string) {
			if strings.Contains(l, "started") {
				select {
				case first <- struct{}{}:
				default:
				}
			}
		})
	}()
	select {
	case <-first:
	case <-time.After(10 * time.Second):
		t.Fatal("proses pembantu tidak mulai")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Stream tidak berhenti setelah cancel (proses bocor)")
	}
}

func TestLogsConcurrentCallbacksKeepAllLines(t *testing.T) {
	f := &fakeRunner{streamFn: func(ctx context.Context, args []string, on func(string)) error {
		var wg sync.WaitGroup
		for g := 0; g < 2; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 2000; i++ {
					on("x")
				}
			}()
		}
		wg.Wait()
		return nil
	}}
	l, err := NewService(f).Logs(context.Background(), "web", 0)
	if err != nil || len(l) != 4000 {
		t.Fatalf("len=%d err=%v", len(l), err)
	}
}

func TestParseInspectDedupeWildcardPorts(t *testing.T) {
	in := `[{"Id":"x","Name":"/web","State":{"Status":"running"},"Config":{"Image":"nginx"},
"NetworkSettings":{"Ports":{"80/tcp":[{"HostIp":"0.0.0.0","HostPort":"8080"},{"HostIp":"::","HostPort":"8080"},{"HostIp":"127.0.0.1","HostPort":"9090"}]}}}]`
	d, err := parseInspect([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Ports) != 2 || d.Ports[0].HostPort != "8080" || d.Ports[1].HostIP != "127.0.0.1" {
		t.Fatalf("ports: %+v", d.Ports)
	}
}

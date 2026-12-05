package docker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// psRow adalah satu baris JSON `docker ps --format '{{json .}}'`.
type psRow struct {
	ID         string `json:"ID"`
	Names      string `json:"Names"`
	Image      string `json:"Image"`
	Command    string `json:"Command"`
	State      string `json:"State"`
	Status     string `json:"Status"`
	Ports      string `json:"Ports"`
	CreatedAt  string `json:"CreatedAt"`
	RunningFor string `json:"RunningFor"`
}

// parseCreatedAt membaca "2024-05-01 10:00:00 +0700 WIB" (abaikan sufiks nama zona).
func parseCreatedAt(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	f := strings.Fields(s)
	if len(f) >= 3 {
		if t, err := time.Parse("2006-01-02 15:04:05 -0700", strings.Join(f[:3], " ")); err == nil {
			return t.Unix()
		}
	}
	return 0
}

// cleanPorts memecah "0.0.0.0:80->80/tcp, [::]:80->80/tcp, 443/tcp" menjadi daftar
// tanpa duplikat IPv6 yang identik dengan IPv4.
func cleanPorts(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return []string{}
	}
	parts := strings.Split(s, ",")
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		key := strings.TrimPrefix(strings.TrimPrefix(p, "0.0.0.0:"), "[::]:")
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

func parsePS(b []byte) ([]Container, error) {
	out := []Container{}
	for _, line := range bytes.Split(b, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var r psRow
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, &Error{CodeCLI, "Keluaran 'docker ps' tidak dapat dibaca: " + err.Error()}
		}
		name := r.Names
		if i := strings.Index(name, ","); i >= 0 {
			name = name[:i]
		}
		out = append(out, Container{
			ID: r.ID, Name: strings.TrimPrefix(name, "/"), Image: r.Image, Command: strings.Trim(r.Command, `"`),
			State: strings.ToLower(r.State), Status: r.Status, Ports: cleanPorts(r.Ports),
			CreatedAt: parseCreatedAt(r.CreatedAt), Created: r.CreatedAt, RunningFor: r.RunningFor,
		})
	}
	return out, nil
}

type inspectDoc struct {
	ID       string `json:"Id"`
	Name     string `json:"Name"`
	Created  string `json:"Created"`
	Path     string `json:"Path"`
	Args     []string
	Image    string `json:"Image"`
	Platform string `json:"Platform"`
	State    struct {
		Status     string
		Running    bool
		Paused     bool
		Restarting bool
		OOMKilled  bool
		ExitCode   int
		Error      string
		StartedAt  string
		FinishedAt string
		Health     *struct{ Status string }
	}
	RestartCount int
	HostConfig   struct {
		Memory        int64
		NanoCpus      int64
		RestartPolicy struct {
			Name              string
			MaximumRetryCount int
		}
	}
	Config struct {
		Image  string
		Env    []string
		Labels map[string]string
	}
	Mounts []struct {
		Type        string
		Name        string
		Source      string
		Destination string
		Mode        string
		RW          bool
	}
	NetworkSettings struct {
		Ports    map[string][]struct{ HostIp, HostPort string }
		Networks map[string]struct {
			IPAddress  string
			Gateway    string
			MacAddress string
			Aliases    []string
		}
	}
}

var zeroTime = regexp.MustCompile(`^0001-01-01`)

func parseInspect(b []byte) (*Detail, error) {
	var docs []inspectDoc
	if err := json.Unmarshal(b, &docs); err != nil {
		return nil, &Error{CodeCLI, "Keluaran 'docker inspect' tidak dapat dibaca: " + err.Error()}
	}
	if len(docs) == 0 {
		return nil, &Error{CodeNotFound, "Container tidak ditemukan (mungkin sudah dihapus)."}
	}
	d := docs[0]
	det := &Detail{
		ID: d.ID, Name: strings.TrimPrefix(d.Name, "/"), Image: d.Config.Image, ImageID: d.Image,
		Command: strings.TrimSpace(d.Path + " " + strings.Join(d.Args, " ")), Created: d.Created,
		State: d.State.Status, Running: d.State.Running, Paused: d.State.Paused, Restarting: d.State.Restarting,
		StartedAt: d.State.StartedAt, FinishedAt: d.State.FinishedAt, ExitCode: d.State.ExitCode,
		OOMKilled: d.State.OOMKilled, StateError: d.State.Error,
		Env: d.Config.Env, Labels: d.Config.Labels, RestartCount: d.RestartCount,
		MemoryLimit: d.HostConfig.Memory, NanoCPUs: d.HostConfig.NanoCpus, Platform: d.Platform,
		Ports: []PortMapping{}, Mounts: []Mount{}, Networks: []Network{},
	}
	if zeroTime.MatchString(det.StartedAt) {
		det.StartedAt = ""
	}
	if zeroTime.MatchString(det.FinishedAt) {
		det.FinishedAt = ""
	}
	if d.State.Health != nil {
		det.Health = d.State.Health.Status
	}
	if det.Env == nil {
		det.Env = []string{}
	}
	if det.Labels == nil {
		det.Labels = map[string]string{}
	}
	rp := d.HostConfig.RestartPolicy
	switch {
	case rp.Name == "":
		det.RestartPolicy = "no"
	case rp.Name == "on-failure" && rp.MaximumRetryCount > 0:
		det.RestartPolicy = fmt.Sprintf("on-failure:%d", rp.MaximumRetryCount)
	default:
		det.RestartPolicy = rp.Name
	}
	ports := make([]string, 0, len(d.NetworkSettings.Ports))
	for k := range d.NetworkSettings.Ports {
		ports = append(ports, k)
	}
	sort.Strings(ports)
	for _, k := range ports {
		binds := d.NetworkSettings.Ports[k]
		if len(binds) == 0 {
			det.Ports = append(det.Ports, PortMapping{Container: k})
			continue
		}
		// Docker melaporkan satu publish sebagai dua binding (0.0.0.0 dan ::); tampilkan sekali.
		seenWildcard := map[string]bool{}
		for _, bd := range binds {
			if bd.HostIp == "" || bd.HostIp == "0.0.0.0" || bd.HostIp == "::" {
				if seenWildcard[bd.HostPort] {
					continue
				}
				seenWildcard[bd.HostPort] = true
			}
			det.Ports = append(det.Ports, PortMapping{Container: k, HostIP: bd.HostIp, HostPort: bd.HostPort})
		}
	}
	for _, m := range d.Mounts {
		det.Mounts = append(det.Mounts, Mount{Type: m.Type, Name: m.Name, Source: m.Source, Destination: m.Destination, Mode: m.Mode, RW: m.RW})
	}
	nets := make([]string, 0, len(d.NetworkSettings.Networks))
	for k := range d.NetworkSettings.Networks {
		nets = append(nets, k)
	}
	sort.Strings(nets)
	for _, k := range nets {
		n := d.NetworkSettings.Networks[k]
		det.Networks = append(det.Networks, Network{Name: k, IP: n.IPAddress, Gateway: n.Gateway, MAC: n.MacAddress, Aliases: n.Aliases})
	}
	return det, nil
}

func parseStats(b []byte) (*Stats, error) {
	line := bytes.TrimSpace(bytes.SplitN(bytes.TrimSpace(b), []byte("\n"), 2)[0])
	if len(line) == 0 {
		return nil, &Error{CodeCLI, "Statistik container tidak tersedia."}
	}
	var r struct {
		CPUPerc  string
		MemUsage string
		MemPerc  string
		NetIO    string
		BlockIO  string
		PIDs     string
	}
	if err := json.Unmarshal(line, &r); err != nil {
		return nil, &Error{CodeCLI, "Keluaran 'docker stats' tidak dapat dibaca: " + err.Error()}
	}
	return &Stats{CPU: r.CPUPerc, MemUsage: r.MemUsage, MemPerc: r.MemPerc, NetIO: r.NetIO, BlockIO: r.BlockIO, PIDs: r.PIDs}, nil
}

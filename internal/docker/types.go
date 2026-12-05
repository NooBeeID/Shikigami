package docker

// Container adalah satu baris daftar container (hasil `docker ps -a`).
type Container struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Image      string   `json:"image"`
	Command    string   `json:"command"`
	State      string   `json:"state"`  // running, exited, paused, restarting, created, dead
	Status     string   `json:"status"` // mis. "Up 3 hours (healthy)"
	Ports      []string `json:"ports"`
	CreatedAt  int64    `json:"createdAt"` // unix detik; 0 bila tak terbaca
	Created    string   `json:"created"`   // teks asli dari CLI (cadangan)
	RunningFor string   `json:"runningFor"`
}

// PortMapping adalah satu pemetaan port container.
type PortMapping struct {
	Container string `json:"container"` // mis. "80/tcp"
	HostIP    string `json:"hostIp,omitempty"`
	HostPort  string `json:"hostPort,omitempty"`
}

// Mount adalah satu mount/volume.
type Mount struct {
	Type        string `json:"type"`
	Name        string `json:"name,omitempty"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Mode        string `json:"mode,omitempty"`
	RW          bool   `json:"rw"`
}

// Network adalah satu koneksi network.
type Network struct {
	Name    string   `json:"name"`
	IP      string   `json:"ip,omitempty"`
	Gateway string   `json:"gateway,omitempty"`
	MAC     string   `json:"mac,omitempty"`
	Aliases []string `json:"aliases,omitempty"`
}

// Detail adalah ringkasan `docker inspect` untuk satu container.
type Detail struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Image         string            `json:"image"`
	ImageID       string            `json:"imageId"`
	Command       string            `json:"command"`
	Created       string            `json:"created"`
	State         string            `json:"state"`
	Running       bool              `json:"running"`
	Paused        bool              `json:"paused"`
	Restarting    bool              `json:"restarting"`
	StartedAt     string            `json:"startedAt"`
	FinishedAt    string            `json:"finishedAt"`
	ExitCode      int               `json:"exitCode"`
	OOMKilled     bool              `json:"oomKilled"`
	StateError    string            `json:"stateError,omitempty"`
	Health        string            `json:"health,omitempty"`
	Ports         []PortMapping     `json:"ports"`
	Env           []string          `json:"env"`
	Mounts        []Mount           `json:"mounts"`
	Networks      []Network         `json:"networks"`
	Labels        map[string]string `json:"labels"`
	RestartPolicy string            `json:"restartPolicy"`
	RestartCount  int               `json:"restartCount"`
	MemoryLimit   int64             `json:"memoryLimit"` // byte; 0 = tanpa batas
	NanoCPUs      int64             `json:"nanoCpus"`    // 0 = tanpa batas
	Platform      string            `json:"platform,omitempty"`
}

// Stats adalah cuplikan `docker stats --no-stream` (teks apa adanya dari CLI).
type Stats struct {
	CPU      string `json:"cpu"`
	MemUsage string `json:"memUsage"`
	MemPerc  string `json:"memPerc"`
	NetIO    string `json:"netIo"`
	BlockIO  string `json:"blockIo"`
	PIDs     string `json:"pids"`
}

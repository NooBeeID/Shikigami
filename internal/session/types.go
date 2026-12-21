package session

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Status adalah status sesi.
type Status string

const (
	StatusRunning Status = "running"
	StatusExited  Status = "exited"
)

// Session adalah deskripsi sebuah sesi PTY.
type Session struct {
	ID          string `json:"id"`          // ULID
	WorkspaceID string `json:"workspaceId"` // string opak, boleh kosong
	ProjectID   string `json:"projectId"`   // string opak, boleh kosong
	Cwd         string `json:"cwd"`
	ProviderID  string `json:"providerId"`         // default "shell"
	PresetID    string `json:"presetId,omitempty"` // launch preset yang dipakai, bila ada
	// ProviderSessionID adalah ID sesi di sisi provider (UUID, hanya claude); dipakai untuk resume.
	ProviderSessionID string    `json:"providerSessionId,omitempty"`
	Status            Status    `json:"status"`
	CreatedAt         time.Time `json:"createdAt"`          // RFC3339 di JSON
	ExitCode          *int      `json:"exitCode,omitempty"` // terisi saat exited
}

// SessionSpec adalah parameter pembuatan sesi.
type SessionSpec struct {
	WorkspaceID, ProjectID, Cwd, ProviderID string
	Cols, Rows                              uint16
	Env                                     []string
	// Preset adalah ID launch preset (kosong = tanpa preset); ProviderID sudah diisi
	// dengan provider dasar preset oleh session.create.
	Preset string
	// Model adalah nama model untuk provider; kosong = default provider.
	// Nilai tidak divalidasi aplikasi (daftar model tidak dikenal); CLI provider
	// yang menolaknya, dan keluar awal itu terlihat sebagai sesi exited
	// (output tetap di scrollback).
	Model string
	// ProviderSessionID: ID sesi provider (claude). Kosong = dibuat otomatis oleh Manager.
	ProviderSessionID string
	// Resume: lanjutkan percakapan ProviderSessionID (claude --resume) alih-alih membuat baru.
	Resume bool
}

// AttachResult adalah hasil Attach: sesi, scrollback, dan offset kumulatif.
type AttachResult struct {
	Session    Session
	Scrollback []byte
	Offset     uint64
	// Cols/Rows adalah ukuran PTY saat ini; klien memutar ulang scrollback pada
	// ukuran ini agar urutan kursor (ConPTY) tidak rusak, lalu fit ulang.
	Cols, Rows uint16
}

var (
	ErrNotFound   = errors.New("sesi tidak ditemukan")
	ErrInvalid    = errors.New("masukan sesi tidak valid")
	ErrNotRunning = errors.New("sesi tidak berjalan")
)

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var (
	idMu       sync.Mutex
	idLastMs   int64
	idLastRand [10]byte
)

// newID membuat ULID 26 karakter yang monotonik dalam proses.
func newID() string {
	idMu.Lock()
	ms := time.Now().UnixMilli()
	if ms > idLastMs {
		idLastMs = ms
		if _, err := rand.Read(idLastRand[:]); err != nil {
			idMu.Unlock()
			panic("session: gagal membaca crypto/rand untuk ULID: " + err.Error())
		}
	} else {
		// ms sama atau jam mundur: pakai idLastMs dan increment bagian acak.
		for i := len(idLastRand) - 1; i >= 0; i-- {
			idLastRand[i]++
			if idLastRand[i] != 0 {
				break
			}
		}
	}
	var b [16]byte
	t := uint64(idLastMs)
	for i := 5; i >= 0; i-- {
		b[i] = byte(t)
		t >>= 8
	}
	copy(b[6:], idLastRand[:])
	idMu.Unlock()

	// 130 bit (2 bit nol di depan), 5 bit per karakter dari MSB.
	out := make([]byte, 26)
	for i := 0; i < 26; i++ {
		// posisi bit awal karakter i dalam aliran 130 bit; bit 0-1 adalah nol.
		start := i*5 - 2
		var v byte
		for j := 0; j < 5; j++ {
			pos := start + j
			v <<= 1
			if pos >= 0 {
				v |= (b[pos/8] >> (7 - uint(pos%8))) & 1
			}
		}
		out[i] = crockford[v]
	}
	return string(out)
}

// newUUID membuat UUID v4 (dipakai sebagai ID sesi claude).
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("session: gagal membaca crypto/rand untuk UUID: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

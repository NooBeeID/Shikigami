package provider

import (
	"fmt"
	"sync/atomic"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

// PresetSpec adalah hasil resolusi sebuah launch preset: provider dasar tetap
// dipakai (integrasi hooks/MCP/status tidak berubah); preset hanya mengganti
// binary dan menambah argumen/env.
type PresetSpec struct {
	ProviderID string
	Binary     string // kosong = binary bawaan provider
	Args       []string
	Env        map[string]string
}

var presetSource atomic.Pointer[func(id string) (PresetSpec, bool)]

// SetPresetSource memasang sumber preset. Nil melepasnya.
func SetPresetSource(fn func(id string) (PresetSpec, bool)) {
	if fn == nil {
		presetSource.Store(nil)
		return
	}
	presetSource.Store(&fn)
}

func lookupPreset(id string) (PresetSpec, bool) {
	src := presetSource.Load()
	if src == nil {
		return PresetSpec{}, false
	}
	return (*src)(id)
}

// ValidatePreset memeriksa preset untuk session.create dan mengembalikan ID
// provider dasarnya. Kegagalan selalu *ipc.Error.
func ValidatePreset(presetID string) (string, error) {
	ps, ok := lookupPreset(presetID)
	if !ok {
		return "", ipc.Errorf(ipc.ErrNotFound, "preset %q tidak ditemukan", presetID)
	}
	p, ok := Get(ps.ProviderID)
	if !ok {
		return "", ipc.Errorf(ipc.ErrInvalid, "preset %q memakai provider %q yang tidak dikenal", presetID, ps.ProviderID)
	}
	if ps.Binary != "" {
		if _, err := LookPath(ps.Binary); err != nil {
			return "", ipc.NewError(ipc.ErrBinary, fmt.Sprintf("preset %q: binary %q tidak ditemukan di PATH; pasang atau tambahkan ke PATH", presetID, ps.Binary))
		}
	} else if _, err := p.Available(); err != nil {
		return "", ipc.NewError(ipc.ErrBinary, err.Error())
	}
	return ps.ProviderID, nil
}

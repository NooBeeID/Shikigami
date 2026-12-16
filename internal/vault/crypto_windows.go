//go:build windows

package vault

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const formatDPAPI byte = 2

type dpapiSealer struct{}

// NewPlatformSealer memakai DPAPI (CryptProtectData, lingkup user Windows).
// AAD dipakai sebagai entropi tambahan. Melindungi dari user lain/salinan
// berkas di mesin lain, BUKAN dari proses lain milik user yang sama.
func NewPlatformSealer(dataDir string) (Sealer, error) { return dpapiSealer{}, nil }

func (dpapiSealer) Name() string { return "dpapi" }
func (dpapiSealer) Strong() bool { return true }

func blobOf(b []byte) windows.DataBlob {
	if len(b) == 0 {
		return windows.DataBlob{}
	}
	return windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func takeBlob(o windows.DataBlob) []byte {
	if o.Data == nil || o.Size == 0 {
		return []byte{}
	}
	out := make([]byte, o.Size)
	copy(out, unsafe.Slice(o.Data, o.Size))
	_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(o.Data)))
	return out
}

func (dpapiSealer) Seal(plain, aad []byte) ([]byte, error) {
	in, ent := blobOf(plain), blobOf(aad)
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, &ent, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, errors.New("DPAPI gagal mengenkripsi data vault")
	}
	return append([]byte{formatDPAPI}, takeBlob(out)...), nil
}

func (dpapiSealer) Open(sealed, aad []byte) ([]byte, error) {
	if len(sealed) < 2 || sealed[0] != formatDPAPI {
		return nil, errSealFormat
	}
	body := sealed[1:]
	in, ent := blobOf(body), blobOf(aad)
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, &ent, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, errors.New("DPAPI gagal mendekripsi data vault (akun Windows berbeda atau data diubah)")
	}
	return takeBlob(out), nil
}

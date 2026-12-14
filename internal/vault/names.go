// Package vault menyimpan credentials per workspace (terenkripsi at-rest) yang
// bisa dipakai agent AI lewat tool MCP tanpa nilai pernah masuk ke UI/prompt.
package vault

// Penamaan tematik. Ini SATU-SATUNYA tempat nama tampilan Vault di backend;
// cermin frontend: frontend/src/modules/vault/names.ts. Ganti nama final
// cukup dengan mengubah kedua berkas ini (nama IPC/tool MCP tetap vault.*).
const (
	// DisplayName adalah nama tematik fitur (Kekkai 結界, segel pelindung).
	DisplayName = "Kekkai"
	// Subtitle adalah nama generik fitur.
	Subtitle = "Vault"
)

// Aliases adalah namespace mention yang berlaku (huruf kecil): @Vault/x, @Kekkai/x.
var Aliases = []string{"vault", "kekkai"}

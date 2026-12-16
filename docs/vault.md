# Kekkai (Vault) — credentials per workspace untuk agent AI

Kekkai (結界, segel pelindung; subtitle **Vault**) menyimpan credentials per workspace, terenkripsi
at-rest, dan bisa dipakai agent AI tanpa nilainya masuk ke UI, prompt, log, atau git.
Nama tampilan ada di satu tempat: `internal/vault/names.go` dan `frontend/src/modules/vault/names.ts`
(tes `mention.test.ts` memastikan keduanya sama). Nama IPC/tool MCP tetap netral (`vault.*`, `vault_*`).

## Memakai

1. Buka rail **Kekkai** → `+` → isi nama (mis. `stripe`), deskripsi, dan nilai (field `value`,
   atau beberapa field seperti `user`/`pass`). Nilai tidak pernah ditampilkan kembali; saat mengubah,
   kolom kosong berarti "pertahankan".
2. Di agent (Claude yang diluncurkan Shikigami) cukup tulis: `coba test pakai credentials @Vault/stripe`
   (alias `@Kekkai/stripe` sama). Di composer mention, mengetik `@Vault/` atau `@Kekkai/` menampilkan autocomplete.
3. Agent memakai tool MCP (server `shikigami-mention`):
   - `vault_list` — nama, deskripsi, jenis, nama field (tanpa nilai).
   - `vault_run(command, env, cwd?, timeout?)` — **disarankan**. Perintah dijalankan daemon dengan secret
     sebagai env var (`env: {"API_TOKEN": "stripe", "DB_USER": "prod-db.user"}`), output di-scrub
     (`«vault:stripe»`), maks 64 KB, timeout default 60 dtk.
   - `vault_get(name, field?)` — nilai mentah (masuk ke transkrip agent). Default entry meminta
     persetujuan user per akses (dialog muncul di aplikasi; tanpa jawaban 90 dtk = ditolak).
     Opsi per entry: `requireConfirm` (vault_get, default ON) dan `confirmRun` (vault_run, default OFF).
4. Riwayat akses (tanpa nilai) ada di panel (ikon ☰) dan `<DataDir>/vault/<workspaceId>.audit.jsonl`.

Scope: vault per workspace. Workspace pemanggil ditentukan dari token sesi MCP; agent tidak bisa
meminta workspace lain (argumen `workspaceId` diabaikan).

## Autocomplete `@Vault/` di UI

- **Input thread** (kolom pesan ke master): mengetik `@Vault/` atau `@Kekkai/` memunculkan daftar entry
  (↑↓ pilih, Enter/Tab sisipkan, Esc tutup). Teks yang dikirim tetap literal `@Kekkai/nama`.
- **Terminal agent (xterm/PTY)**: program di dalam terminal memegang buffer inputnya sendiri, jadi Shikigami
  hanya bisa *memperkirakan* apa yang sedang diketik (`vault/line-tracker.ts`: melacak karakter yang diketik,
  mereset saat Enter/Tab/Ctrl-*/panah/paste). Bila cocok, muncul overlay di kiri-bawah terminal; saat overlay
  terbuka ↑↓/Enter/Tab/Esc dipakai overlay. Memilih hanya mengetikkan sisa nama + spasi ke terminal. Batasan:
  tidak muncul bila Anda memindah kursor/mengedit di tengah baris, memakai riwayat, atau menempel; overlay tidak
  menempel di kursor; Enter saat overlay terbuka menyisipkan saran (bukan mengirim).
- **Prompt bar (opsional, akurat)**: tombol ⌨ di pojok kanan-atas terminal, atau ⌘L / **Ctrl+Shift+L** saat fokus di
  terminal (⌘K/Ctrl+Shift+K sudah dipakai palette), membuka kolom input multi-baris di bawah terminal. Default
  tersembunyi (dan saat tersembunyi tidak menyentuh tombol apa pun milik agent); status buka/tutup diingat per sesi
  selama aplikasi hidup. Ketik `@Vault/` / `@Kekkai/` → daftar muncul di atas bar (Enter/Tab memilih, bukan mengirim).
  Enter mengirim seluruh teks **literal** ke PTY lalu menekan Enter, Shift+Enter = baris baru, Esc / tombol / pintasan
  menutup bar dan mengembalikan fokus ke terminal. Teks multi-baris dikirim lewat `term.paste` (bracketed paste bila
  program memintanya; Claude Code/Codex memintanya). Pada shell tanpa bracketed paste, tiap baris dieksekusi berurutan.
  Saat bar terbuka, overlay perkiraan di atas dimatikan agar tidak dobel.
- Composer mention lama (`MentionComposer`) memakai komponen yang sama, tetapi tidak dirender oleh shell v2.

## Penyimpanan & enkripsi

`<DataDir>/vault/<workspaceId>.json` (0600): metadata plaintext, setiap nilai tersegel per field
dengan AAD `workspaceId|entryId|field` (blob tak bisa ditukar antar entry).

| OS | Mekanisme | Catatan |
|----|-----------|---------|
| Windows | DPAPI (`CryptProtectData`, lingkup user) | Melindungi dari user lain/salinan berkas; **bukan** dari proses lain milik user yang sama |
| macOS | Kunci master 32 B di Keychain (`security` CLI) + AES-256-GCM | Saat pembuatan pertama kunci muncul sesaat di argv `security`; jika Keychain gagal → fallback berkas |
| Linux/lainnya | AES-256-GCM + kunci di `<DataDir>/vault/.mk` (0600) | **Lemah** (setara obfuscation); UI menampilkan peringatan |

## System prompt

Saat sesi Claude diluncurkan (dan workspace punya entry), Shikigami menambahkan blok ke
`--append-system-prompt-file` (digabung dengan file Grimoire bila ada): hanya **nama + deskripsi + nama field**
dan aturan "`@Vault/x` / `@Kekkai/x` = rujukan entry, panggil `vault_run`". Nama & deskripsi ikut dikirim ke
provider LLM — jangan taruh rahasia di deskripsi. Matikan per workspace dengan `config.vaultInject = false`.
Entry yang dibuat setelah sesi berjalan tetap bisa dipakai lewat `vault_list`, tetapi sesi yang dimulai saat
vault masih kosong tidak diberi tahu aturannya (mulai ulang sesi).

## Batasan & risiko (jujur)

- Apa pun yang dikembalikan `vault_get` masuk transkrip agent dan bisa terkirim ke provider LLM → pakai `vault_run`.
- Scrub bukan jaminan: nilai yang ditransformasi/dipotong (selain varian raw/base64/URL/JSON/shell-quote/baris) bisa lolos.
- Agent masih bisa mengirim secret ke host lain lewat `vault_run` (mis. `curl` ke server lain). Mitigasi: `confirmRun`,
  audit. Allowlist command belum ada.
- Prompt injection dari konten repo/web bisa menyuruh agent memanggil `vault_get`; konfirmasi per akses (default) adalah pelindung.
- Provider yang didukung: **Claude** (MCP + prompt otomatis). Codex belum: `Capabilities.MCP=false` di repo ini sehingga
  server MCP tidak dipasang; prompt sengaja tidak disuntik. Agent yang dijalankan manual di luar Shikigami tidak punya token sesi.
- Vault workspace yang dihapus tidak otomatis dibersihkan (`Manager.DeleteWorkspace` tersedia, belum dipanggil dari event workspace).
- Belum ada: reveal nilai ke UI, scratchpad, migrasi password dbclient/GrimoireKey ke Sealer yang sama.

## IPC (daemon)

`vault.status`, `vault.list`, `vault.upsert`, `vault.delete`, `vault.audit`, `vault.approvals.pending`,
`vault.approvals.respond`; event `vault.changed`, `vault.approval.requested|resolved`. Tidak ada method yang mengembalikan nilai.

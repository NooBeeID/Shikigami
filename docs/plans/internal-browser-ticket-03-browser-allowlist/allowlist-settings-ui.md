# Plan: Halaman Settings Browser untuk mengelola allowlist

## Metadata

- Tiket: `docs/tickets/internal-browser-ticket-03-browser-allowlist.md` (id `internal-browser-ticket-03-browser-allowlist`)
- Fitur: `allowlist-settings-ui`
- Overview (kontrak bersama, bagian 2.3 dan 2.4): `docs/plans/internal-browser-ticket-03-browser-allowlist/overview.md`
- ownedPaths:
  - `frontend/src/modules/settings/browser/BrowserSettingsPage.svelte`
  - `frontend/src/modules/settings/browser/index.ts`
  - `frontend/src/modules/settings/browser/client.ts`
  - `frontend/src/modules/settings/browser/store.ts`
- Depends on foundation: tidak (foundation hanya Go; frontend tidak butuh). RPC `browser.allowlist.get/set` dikerjakan fitur paralel `allowlist-daemon`; selama daemon belum tersambung `call` bisa gagal dan halaman harus menampilkan galat dengan baik.

## Tujuan

Membuat halaman Settings "Browser" (id `browser`, order 18) untuk mengelola allowlist host global proxy browser internal: daftar host bawaan (label "bawaan", tanpa hapus) dan host pengguna (tombol hapus), input + "Tambah" dengan validasi sisi klien, konfirmasi peringatan keamanan (Izinkan/Batal) sebelum menyimpan, hapus langsung, galat RPC tampil, daftar dimuat ulang tiap halaman dibuka, catatan bahwa allowlist berlaku global. Plus `openBrowserSettings(prefillHost?)` dan listener `postMessage` `allow-host` terverifikasi. Semua teks UI Indonesia; identifier Inggris.

## Path yang dimiliki

HANYA boleh membuat/mengubah empat file di `frontend/src/modules/settings/browser/` di atas. Dilarang menyentuh: `frontend/src/modules/settings/index.ts` (wiring), `settings/pages.ts`, `settings/store.ts`, `settings/agents/`, `frontend/src/modules/browser/`, `frontend/src/lib/ipc`, `internal/`, `cmd/`, dan `overview.md`. Jangan menambah dependensi atau unit test.

## Kontrak

Disediakan (persis, lihat overview 2.3):

```ts
// client.ts
export const DEFAULT_HOSTS: readonly string[];                // ['localhost','127.0.0.1','[::1]']
export function getAllowlist(): Promise<{ hosts: string[] }>; // call('browser.allowlist.get')
export function setAllowlist(hosts: string[]): Promise<void>; // call('browser.allowlist.set', { hosts })
export function validateHostInput(raw: string): { ok: true; host: string } | { ok: false; error: string };
// store.ts
export const pendingHost: Writable<string | null>;
// index.ts
export function openBrowserSettings(prefillHost?: string): void;
```

Dipakai:
- `call` dari `../../../lib/ipc` (pola `settings/agents/client.ts`).
- `registerSettingsPage` dari `../pages`; `openSettings(pageId)` dari `../store` (store settings, hanya diimpor, tidak diubah).
- RPC `browser.allowlist.get {}` -> `{hosts: string[]}` (default dulu, lalu pengguna terurut); `browser.allowlist.set {hosts: string[]}` -> `{}` (REPLACE daftar pengguna; galat backend berbahasa Indonesia, diteruskan apa adanya).
- Pesan masuk: `{src:'shikigami-browser', type:'allow-host', host:string}`.
- Variabel CSS: `--fg`, `--fg-muted`, `--bg`, `--bg-elev`, `--bg-hover`, `--border`, `--accent`, `--danger` (dengan fallback seperti di `AgentsPage.svelte`).

## Langkah

Baca dulu `frontend/src/modules/settings/agents/{index.ts,client.ts,AgentsPage.svelte}` sebagai pola gaya (tombol, `.error`, `.muted`, `ul/li`, `.badge`), hanya baca.

### 1. `client.ts`

```ts
import { call } from '../../../lib/ipc';

export const DEFAULT_HOSTS: readonly string[] = ['localhost', '127.0.0.1', '[::1]'];

export function getAllowlist(): Promise<{ hosts: string[] }> {
  return call<{ hosts?: string[] } | null>('browser.allowlist.get').then((r) => ({ hosts: r?.hosts ?? [] }));
}
export function setAllowlist(hosts: string[]): Promise<void> {
  return call('browser.allowlist.set', { hosts }).then(() => undefined);
}
```

`validateHostInput(raw)` mencerminkan `NormalizeHost` (overview 2.1), urutan pemeriksaan:
1. `s = raw.trim().toLowerCase()`. Kosong -> `{ok:false, error:'Host tidak boleh kosong.'}`.
2. Tolak bila mengandung `://`, `/`, `?`, `#`, `@`, whitespace (`/\s/`), atau `*` dengan pesan Indonesia spesifik (mis. `'Tulis host saja tanpa skema atau path, mis. staging.example.test atau 192.168.1.20:8080.'`; untuk `*`: `'Wildcard (*) tidak didukung; tulis host lengkap.'`; spasi: `'Host tidak boleh mengandung spasi.'`). Pesan menyebut entri mentah bila singkat.
3. Pisahkan port: bila `s` diawali `[` -> cari `]`; bagian dalam kurung harus berisi `:` dan hanya `[0-9a-f:.]` (IPv6 sederhana), sisanya setelah `]` harus kosong atau `:<port>`; hostname = `[...]`. Selain itu: bila ada tepat satu `:` -> pisah di `:` terakhir (lebih dari satu `:` tanpa kurung -> galat `'IPv6 harus ditulis dalam kurung, mis. [::1].'`). Port: `/^\d+$/` dan 1..65535, selain itu galat `'Port harus angka 1-65535.'`.
4. Untuk hostname non-IPv6: buang satu atau lebih titik di akhir (`replace(/\.+$/, '')` cukup satu `.`; gunakan hanya satu titik akhir), lalu kosong -> galat; panjang > 253 -> galat; pecah per `.`; tiap label harus cocok `/^[a-z0-9-]+$/`, tidak kosong (`a..b` ditolak), tidak diawali/diakhiri `-`. Label tunggal (`devbox`) diterima. IPv4 lolos aturan label yang sama.
5. Kembalikan `{ok:true, host}` dengan bentuk kanonik `hostname` atau `hostname:port`.

Wajib: `http://x`, `x/y`, `*`, `*.com`, kosong, `a b`, `a..b`, port 0, port 65536 ditolak; `Staging.Example.test` -> `staging.example.test`, `192.168.1.20:8080`, `[::1]:3000`, `devbox` diterima.

Ekspor juga helper murni `hostnameOnly(host: string): string` (huruf kecil, buang port dan kurung tidak, IPv6 tetap `[::1]`; kira-kira: bila diawali `[` ambil sampai `]` inklusif, selain itu potong di `:`), dipakai halaman untuk menolak host yang hostname-nya bawaan.

### 2. `store.ts`

```ts
import { writable, type Writable } from 'svelte/store';
// Host yang akan diisi ke input saat halaman Browser dibuka (dari openBrowserSettings / pesan allow-host).
export const pendingHost: Writable<string | null> = writable(null);
```

Hanya itu; tidak mengimpor `index.ts` atau halaman (hindari siklus).

### 3. `index.ts`

- Impor `registerSettingsPage` dari `../pages`, `openSettings` dari `../store`, `BrowserSettingsPage` dari `./BrowserSettingsPage.svelte`, `pendingHost` dari `./store`, `validateHostInput` dari `./client`.
- `registerSettingsPage({ id: 'browser', title: 'Browser', order: 18, component: BrowserSettingsPage });`
- ```ts
  export function openBrowserSettings(prefillHost?: string): void {
    pendingHost.set(prefillHost ?? null);
    openSettings('browser');
  }
  ```
  (set `pendingHost` DULU sebelum `openSettings` agar halaman yang baru mount langsung membacanya.)
- Listener, dipasang sekali tingkat modul:
  ```ts
  const ALLOWED_ORIGIN = /^http:\/\/127\.0\.0\.1:\d+$/;
  function onAllowHostMessage(event: MessageEvent): void {
    if (!ALLOWED_ORIGIN.test(event.origin)) return;
    const d = event.data as { src?: unknown; type?: unknown; host?: unknown } | null;
    if (!d || typeof d !== 'object') return;
    if (d.src !== 'shikigami-browser' || d.type !== 'allow-host') return;
    if (typeof d.host !== 'string') return;
    const v = validateHostInput(d.host);
    if (!v.ok) return;
    openBrowserSettings(v.host);
  }
  if (typeof window !== 'undefined') window.addEventListener('message', onAllowHostMessage);
  ```
  Semua kegagalan diabaikan diam-diam. Impor modul hanya dievaluasi sekali oleh bundler sehingga listener terpasang sekali; tidak perlu flag tambahan, tetapi boleh pakai guard variabel modul bila HMR dikhawatirkan.

### 4. `BrowserSettingsPage.svelte` (Svelte 5 runes, `<script lang="ts">`)

State: `hosts: string[]` (efektif dari daemon), `loading`, `loadError: string | null`, `actionError: string | null` (galat RPC tambah/hapus), `input`, `inputError: string | null`, `confirmHost: string | null` (host yang menunggu konfirmasi), `busy` (mencegah klik ganda), `inputEl` (bind:this).

Turunan: `userHosts = $derived(hosts.filter(h => !DEFAULT_HOSTS.includes(h)))`; daftar bawaan yang ditampilkan = `DEFAULT_HOSTS` (selalu tampil, walau muat gagal).

Perilaku:
- `onMount` -> `void reload()`. `reload()` memanggil `getAllowlist()`; sukses -> `hosts = r.hosts`, `loadError = null`; gagal -> `loadError = pesan galat` (`e instanceof Error ? e.message : String(e)`), tampil dengan tombol "Coba lagi". Karena komponen dibuat ulang tiap halaman dibuka, daftar selalu termuat ulang dari daemon.
- Prefill: `$effect` yang membaca `$pendingHost`; bila bukan null: `input = $pendingHost; inputError = null; confirmHost = null; pendingHost.set(null); tick().then(() => inputEl?.focus())`. Berjalan juga bila halaman sudah terbuka saat pesan datang. TIDAK memanggil tambah otomatis.
- `startAdd()` (submit form / Enter / tombol "Tambah"): kosongkan `actionError`; `validateHostInput(input)`; gagal -> `inputError = error`, return (tanpa RPC). Sukses: bila `hostnameOnly(host)` ada di `DEFAULT_HOSTS` -> `inputError = 'Host ini sudah bawaan dan selalu diizinkan.'`; bila `hosts.includes(host)` -> `inputError = 'Host ini sudah ada di daftar.'`; selain itu `confirmHost = host`.
- Kotak konfirmasi inline (bukan modal baru; blok `role="alertdialog"` / `role="alert"` di bawah input) tampil saat `confirmHost !== null`: judul "Izinkan host ini?", teks: "Respons dari host `<host>` akan dilepas dari header keamanannya (X-Frame-Options, CSP frame-ancestors) agar bisa tampil di tab browser. Tambahkan hanya host yang kamu percaya." Tombol "Izinkan" dan "Batal". Batal -> `confirmHost = null` (tidak ada RPC). Izinkan -> `confirmAdd()`.
- `confirmAdd()`: `busy = true`; `await setAllowlist([...userHosts, confirmHost])`; sukses -> `await reload()`, `input = ''`, `confirmHost = null`; gagal -> `actionError = pesan`, `confirmHost = null`, `hosts` TIDAK diubah (jangan optimistik). `finally busy = false`.
- `remove(host)`: tanpa peringatan; `await setAllowlist(userHosts.filter(h => h !== host))`; sukses -> `await reload()`; gagal -> `actionError`, daftar lokal tidak berubah. Tombol hapus `aria-label={`Hapus ${host}`}`, hanya pada host pengguna.
- Mengetik di input menghapus `inputError`.
- Sumber kebenaran daftar setelah mutasi selalu hasil `reload()` dari daemon (sudah normalisasi/urut).

Markup (semua teks Indonesia): `<h2>Browser</h2>`; paragraf `muted` penjelasan singkat + catatan statis: "Daftar ini berlaku global untuk semua workspace."; bagian "Host yang diizinkan" berisi `<ul>`: baris bawaan (nama host monospace + badge "bawaan", tanpa tombol) lalu baris pengguna (nama host + tombol "Hapus"); bila `userHosts` kosong dan tidak loading tampil `muted` "Belum ada host tambahan."; saat `loading` awal tampil "Memuat..."; form: `<label for="browser-allow-host">Tambah host</label>`, `<input id="browser-allow-host" bind:this={inputEl} placeholder="mis. staging.example.test atau 192.168.1.20:8080" autocomplete="off" spellcheck="false">` + tombol "Tambah" (disabled saat `busy`); `inputError` di bawah input sebagai `<div class="error" role="alert">`; `loadError` dan `actionError` sebagai `.error` `role="alert"` terpisah. Gaya: salin pola `<style>` `AgentsPage.svelte` (`li`, `.badge`, `.error`, `button`, `textarea`->`input`), tanpa `!important`; badge "bawaan" memakai gaya netral (`var(--fg-muted)` / `var(--border)`). Pastikan fokus terlihat (`:focus-visible`).

### 5. Guard

Dari `frontend/`: `npm run build` harus lulus; `npm run check` informatif, tidak boleh ada galat baru pada empat file ini.

## Perubahan

Dibuat (baru):
- `frontend/src/modules/settings/browser/client.ts`
- `frontend/src/modules/settings/browser/store.ts`
- `frontend/src/modules/settings/browser/index.ts`
- `frontend/src/modules/settings/browser/BrowserSettingsPage.svelte`

Tidak ada file lain yang diubah.

## Wiring

Yang diekspos untuk disambungkan langkah Wiring (JANGAN dikerjakan di sini):
- Modul `frontend/src/modules/settings/browser/index.ts` mendaftarkan halaman `browser` (order 18) dan memasang listener `allow-host` hanya dengan diimpor. Wiring menambah satu baris `import './browser';` di `frontend/src/modules/settings/index.ts` di samping `import './agents';`.
- `openBrowserSettings(prefillHost?)` diekspor dari `index.ts` untuk pemakaian lain bila diperlukan.
- Bergantung pada RPC `browser.allowlist.get/set` dari `allowlist-daemon` (disambungkan di daemon oleh Wiring).

## Selesai bila

- Empat file ada di `frontend/src/modules/settings/browser/` dan tidak ada file lain di luar itu yang berubah (`git status` hanya menampilkan folder ini untuk bagian frontend).
- `cd frontend && npm run build` sukses (guard utama; tanpa unit test); `npm run check` tidak menambah galat pada file-file ini.
- Kode memenuhi acceptance criteria tiket untuk fitur ini: bawaan berlabel tanpa hapus; Tambah memicu peringatan dan hanya menyimpan setelah Izinkan; input tidak valid (`http://x`, `x/y`, `*`, `*.com`, kosong, berspasi) ditolak tanpa RPC; hapus memanggil `set` tanpa host itu; galat RPC tampil tanpa mengubah daftar; daftar dimuat ulang tiap halaman dibuka; `openBrowserSettings('staging.test')` mengisi input tanpa menambah; pesan `allow-host` dari origin selain `^http://127\.0\.0\.1:\d+$` atau host tidak valid diabaikan; seluruh teks UI Indonesia.

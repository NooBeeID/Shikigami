import { call } from '../../../lib/ipc';

export const DEFAULT_HOSTS: readonly string[] = ['localhost', '127.0.0.1', '[::1]'];

// Galat backend (bahasa Indonesia) diteruskan apa adanya.
export function getAllowlist(): Promise<{ hosts: string[] }> {
  return call<{ hosts?: string[] } | null>('browser.allowlist.get').then((r) => ({ hosts: r?.hosts ?? [] }));
}

export function setAllowlist(hosts: string[]): Promise<void> {
  return call('browser.allowlist.set', { hosts }).then(() => undefined);
}

export type HostValidation = { ok: true; host: string } | { ok: false; error: string };

function fail(error: string): HostValidation {
  return { ok: false, error };
}

function shortRaw(raw: string): string {
  const t = raw.trim();
  return t.length <= 40 ? `"${t}"` : 'Entri';
}

// Mencerminkan NormalizeHost di backend.
export function validateHostInput(raw: string): HostValidation {
  const s = raw.trim().toLowerCase();
  if (s === '') return fail('Host tidak boleh kosong.');
  const label = shortRaw(raw);
  if (s.includes('://') || /[/?#@]/.test(s)) {
    return fail(`${label} tidak valid. Tulis host saja tanpa skema atau path, mis. staging.example.test atau 192.168.1.20:8080.`);
  }
  if (/\s/.test(s)) return fail('Host tidak boleh mengandung spasi.');
  if (s.includes('*')) return fail('Wildcard (*) tidak didukung; tulis host lengkap.');

  let hostname: string;
  let port = '';
  if (s.startsWith('[')) {
    const end = s.indexOf(']');
    if (end < 0) return fail(`${label} tidak valid: kurung IPv6 tidak ditutup.`);
    const inner = s.slice(1, end);
    if (!inner.includes(':') || !/^[0-9a-f:.]+$/.test(inner)) {
      return fail(`${label} bukan alamat IPv6 yang valid, mis. [::1].`);
    }
    const rest = s.slice(end + 1);
    if (rest !== '') {
      if (!rest.startsWith(':')) return fail(`${label} tidak valid setelah kurung IPv6.`);
      port = rest.slice(1);
    }
    hostname = s.slice(0, end + 1);
    if (rest !== '' && port === '') return fail('Port harus angka 1-65535.');
  } else {
    const colons = s.split(':').length - 1;
    if (colons > 1) return fail('IPv6 harus ditulis dalam kurung, mis. [::1].');
    if (colons === 1) {
      const i = s.lastIndexOf(':');
      hostname = s.slice(0, i);
      port = s.slice(i + 1);
      if (port === '') return fail('Port harus angka 1-65535.');
    } else {
      hostname = s;
    }
    if (hostname.endsWith('.')) hostname = hostname.slice(0, -1);
    if (hostname === '') return fail(`${label} tidak valid: nama host kosong.`);
    if (hostname.length > 253) return fail(`${label} terlalu panjang (maksimal 253 karakter).`);
    for (const l of hostname.split('.')) {
      if (l === '') return fail(`${label} tidak valid: label kosong (titik berurutan).`);
      if (!/^[a-z0-9-]+$/.test(l)) return fail(`${label} mengandung karakter yang tidak diizinkan.`);
      if (l.startsWith('-') || l.endsWith('-')) {
        return fail(`${label} tidak valid: label tidak boleh diawali atau diakhiri tanda hubung.`);
      }
    }
  }
  if (port !== '') {
    const n = Number(port);
    if (!/^\d+$/.test(port) || n < 1 || n > 65535) return fail('Port harus angka 1-65535.');
    return { ok: true, host: `${hostname}:${n}` };
  }
  return { ok: true, host: hostname };
}

// Hostname tanpa port, huruf kecil; IPv6 tetap berkurung.
export function hostnameOnly(host: string): string {
  const s = host.toLowerCase();
  if (s.startsWith('[')) {
    const end = s.indexOf(']');
    return end < 0 ? s : s.slice(0, end + 1);
  }
  const i = s.indexOf(':');
  return i < 0 ? s : s.slice(0, i);
}

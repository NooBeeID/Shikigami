import { VAULT_ALIASES } from './names';

export function isVaultNamespace(ns: string): boolean {
  return (VAULT_ALIASES as readonly string[]).includes(ns.toLowerCase());
}

export interface VaultQuery {
  /** Indeks karakter pertama nama entry (setelah '/'). */
  start: number;
  /** Awalan nama yang sudah diketik (huruf kecil). */
  query: string;
}

/**
 * Mendeteksi `@Vault/xxx` / `@Kekkai/xxx` tepat di depan caret untuk autocomplete.
 * Mengembalikan null untuk namespace lain (mis. `@agent/x`) dan mention biasa.
 */
export function vaultQuery(input: string, caret: number): VaultQuery | null {
  const head = input.slice(0, caret);
  const m = /(^|\s)@([a-z0-9-]+)\/([a-z0-9._-]*)$/i.exec(head);
  if (!m || !isVaultNamespace(m[2])) return null;
  return { start: head.length - m[3].length, query: m[3].toLowerCase() };
}

/** Semua rujukan @Vault/nama atau @Kekkai/nama di teks (nama huruf kecil, tanpa duplikat). */
export function findVaultRefs(text: string): string[] {
  const out = new Set<string>();
  const re = /(^|\s)@([a-z0-9-]+)\/([a-z0-9][a-z0-9._-]*)/gi;
  for (const m of text.matchAll(re)) {
    if (isVaultNamespace(m[2])) out.add(m[3].toLowerCase().replace(/[.]+$/, ''));
  }
  return [...out];
}

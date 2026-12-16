import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { findVaultRefs, isVaultNamespace, vaultQuery } from './mention';
import { VAULT_ALIASES, VAULT_NAME, VAULT_SUBTITLE } from './names';

describe('vaultQuery', () => {
  it('mendeteksi @Vault/ dan @Kekkai/ (case-insensitive)', () => {
    expect(vaultQuery('@Vault/', 7)).toEqual({ start: 7, query: '' });
    expect(vaultQuery('@Vault/pro', 10)).toEqual({ start: 7, query: 'pro' });
    expect(vaultQuery('coba test @kekkai/a.b-c', 23)).toEqual({ start: 18, query: 'a.b-c' });
    expect(vaultQuery('x @KEKKAI/Db', 12)).toEqual({ start: 10, query: 'db' });
  });
  it('mengabaikan namespace lain dan mention biasa', () => {
    expect(vaultQuery('@agent/x', 8)).toBeNull();
    expect(vaultQuery('@agent', 6)).toBeNull();
    expect(vaultQuery('mail@Vault/x', 12)).toBeNull(); // bukan di awal kata
    expect(vaultQuery('@Vault', 6)).toBeNull();
  });
  it('hanya melihat teks sebelum caret', () => {
    expect(vaultQuery('@Vault/abc def', 8)).toEqual({ start: 7, query: 'a' });
  });
});

describe('findVaultRefs', () => {
  it('mengumpulkan rujukan unik huruf kecil', () => {
    expect(findVaultRefs('pakai @Vault/Stripe lalu @Kekkai/db.prod dan @vault/stripe, @agent/x')).toEqual(['stripe', 'db.prod']);
  });
});

describe('penamaan', () => {
  it('alias termasuk vault & kekkai dan cocok dengan nama tematik', () => {
    expect(isVaultNamespace('Vault')).toBe(true);
    expect(isVaultNamespace('KEKKAI')).toBe(true);
    expect(isVaultNamespace('maki')).toBe(false);
    expect(VAULT_ALIASES).toContain(VAULT_NAME.toLowerCase());
    expect(VAULT_ALIASES).toContain(VAULT_SUBTITLE.toLowerCase());
  });
  it('konstanta frontend sama dengan backend (internal/vault/names.go)', () => {
    const go = readFileSync(fileURLToPath(new URL('../../../../internal/vault/names.go', import.meta.url)), 'utf8');
    expect(go).toContain(`DisplayName = "${VAULT_NAME}"`);
    expect(go).toContain(`Subtitle = "${VAULT_SUBTITLE}"`);
    const aliases = /Aliases = \[\]string\{([^}]*)\}/.exec(go)![1].split(',').map((s) => s.trim().replace(/"/g, '')).filter(Boolean);
    expect(aliases).toEqual([...VAULT_ALIASES]);
  });
});

describe('UI tidak pernah memuat nilai dari server', () => {
  it('form tidak mengisi nilai dari entry yang diedit', () => {
    const src = readFileSync(fileURLToPath(new URL('./VaultEntryForm.svelte', import.meta.url)), 'utf8');
    // semua row dari server dibuat dengan value: ''
    expect(src).toMatch(/existing: true, hasValue: f\.hasValue/);
    expect(src).toMatch(/value: '', existing: true/);
    expect(src).not.toMatch(/value:\s*f\.(value|secret)/);
  });
  it('tipe VaultEntry tidak punya field nilai', () => {
    const src = readFileSync(fileURLToPath(new URL('./client.ts', import.meta.url)), 'utf8');
    const entry = /export interface VaultEntry \{[\s\S]*?\n\}/.exec(src)![0];
    expect(entry).not.toMatch(/^\s*(value|secret|password)\??:/m);
  });
});

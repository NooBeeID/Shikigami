import { describe, expect, it } from 'vitest';
import { mentionQuery, parseMention } from './mention-client';

// Regresi: perilaku @agent/@sesi lama tidak boleh berubah oleh dukungan @Vault/.
describe('parseMention (regresi)', () => {
  it('mem-parse @nama pesan', () => {
    expect(parseMention('@claude-app-1 halo dunia')).toEqual({ name: 'claude-app-1', text: 'halo dunia' });
    expect(parseMention('  @Planner  tolong\nbaris dua')).toEqual({ name: 'planner', text: 'tolong\nbaris dua' });
    expect(parseMention('@solo')).toEqual({ name: 'solo', text: '' });
  });
  it('menolak non-mention', () => {
    expect(parseMention('halo @x')).toBeNull();
    expect(parseMention('')).toBeNull();
  });
  it('rujukan Vault bukan nama sesi/agent', () => {
    expect(parseMention('@Vault/stripe test')).toBeNull();
    expect(parseMention('@kekkai/db')).toBeNull();
    expect(parseMention('@vault hai')).toBeNull();
  });
  it('agent bernama mirip tetap valid', () => {
    expect(parseMention('@vaultkeeper hi')).toEqual({ name: 'vaultkeeper', text: 'hi' });
  });
});

describe('mentionQuery (regresi)', () => {
  it('query nama biasa', () => {
    expect(mentionQuery('@cl', 3)).toEqual({ start: 0, query: 'cl' });
    expect(mentionQuery('halo @Pla', 9)).toEqual({ start: 5, query: 'pla' });
    expect(mentionQuery('@', 1)).toEqual({ start: 0, query: '' });
    expect(mentionQuery('tanpa mention', 5)).toBeNull();
  });
  it('tidak memicu menu agent untuk rujukan Vault', () => {
    expect(mentionQuery('@Vault/st', 9)).toBeNull();
  });
});

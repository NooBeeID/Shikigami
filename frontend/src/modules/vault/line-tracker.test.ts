import { describe, expect, it } from 'vitest';
import { LineTracker } from './line-tracker';

function typed(s: string, t = new LineTracker()): LineTracker {
  for (const ch of s) t.feed(ch); // terminal mengirim per ketikan
  return t;
}

describe('LineTracker', () => {
  it('melacak @Vault/ saat diketik karakter demi karakter', () => {
    expect(typed('coba test pakai @Vault/').query()).toEqual({ start: 23, query: '' });
    expect(typed('pakai @kekkai/pro').query()).toEqual({ start: 14, query: 'pro' });
  });
  it('backspace mengoreksi', () => {
    const t = typed('@Vault/prx');
    t.feed('\x7f');
    expect(t.query()?.query).toBe('pr');
    typed('\x7f\x7f\x7f\x7f\x7f\x7f\x7f', t); // menghapus sampai "@" hilang
    expect(t.query()).toBeNull();
  });
  it('Enter, Tab, Ctrl-*, dan escape (panah dsb) mereset', () => {
    for (const k of ['\r', '\n', '\t', '\x03', '\x15', '\x1b[A', '\x1b[D', '\x1b[200~x']) {
      const t = typed('@Vault/pr');
      t.feed(k);
      expect(t.query()).toBeNull();
      expect(t.text).toBe('');
    }
  });
  it('paste satu potong (bukan escape) tetap dilacak', () => {
    const t = new LineTracker();
    t.feed('lihat @Vault/st');
    expect(t.query()?.query).toBe('st');
  });
  it('mention biasa & namespace lain tidak memicu', () => {
    expect(typed('@planner halo').query()).toBeNull();
    expect(typed('@agent/x').query()).toBeNull();
    expect(typed('email@Vault/x').query()).toBeNull();
  });
  it('setelah spasi tidak ada query lagi', () => {
    expect(typed('@Vault/prod-db ').query()).toBeNull();
  });
  it('buffer dibatasi', () => {
    const t = new LineTracker();
    t.feed('x'.repeat(1000));
    expect(t.text.length).toBeLessThanOrEqual(200);
  });
});

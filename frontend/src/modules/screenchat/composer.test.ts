import { describe, expect, it, vi } from 'vitest';
import { cancelReply, discard, emptyComposer, onText, recapture, replyTo } from './composer';

describe('composer', () => {
  it('membekukan frame sekali saat mulai mengetik', () => {
    const capture = vi.fn(() => 'F1');
    let c = onText(emptyComposer, 'i', capture);
    c = onText(c, 'ini', capture);
    expect(capture).toHaveBeenCalledTimes(1);
    expect(c).toMatchObject({ text: 'ini', frame: 'F1' });
  });

  it('membuang frame saat kotak dikosongkan, lalu menangkap lagi', () => {
    let n = 0;
    const capture = () => `F${++n}`;
    let c = onText(emptyComposer, 'a', capture);
    c = onText(c, '', capture);
    expect(c.frame).toBeNull();
    c = onText(c, 'b', capture);
    expect(c.frame).toBe('F2');
  });

  it('tidak menangkap lagi setelah dibuang pengguna', () => {
    const capture = vi.fn(() => 'F1');
    let c = discard(onText(emptyComposer, 'a', capture));
    c = onText(c, 'ab', capture);
    expect(c.frame).toBeNull();
    expect(capture).toHaveBeenCalledTimes(1);
  });

  it('frame hasil Ambil ulang sebelum mengetik tidak tertimpa', () => {
    const c = onText(recapture(emptyComposer, () => 'DIPILIH'), 'i', () => 'BARU');
    expect(c).toEqual({ text: 'i', frame: 'DIPILIH' });
  });

  it('ambil ulang mengganti frame', () => {
    const c = recapture({ text: 'a', frame: 'F1' }, () => 'F2');
    expect(c).toEqual({ text: 'a', frame: 'F2' });
  });
});

describe('balas', () => {
  const quote = { role: 'ai' as const, text: 'Kunci unik.' };

  it('memakai frame pesan yang dibalas tanpa memotret lagi', () => {
    const capture = vi.fn(() => 'BARU');
    let c = replyTo(emptyComposer, quote, 'LAMA');
    c = onText(c, 'contohnya?', capture);
    c = onText(c, '', capture);
    c = onText(c, 'lalu?', capture);
    expect(capture).not.toHaveBeenCalled();
    expect(c).toEqual({ text: 'lalu?', frame: 'LAMA', reply: quote });
  });

  it('pesan tanpa frame dibalas tanpa frame', () => {
    const c = onText(replyTo({ text: 'a', frame: 'F' }, quote, null), 'ab', () => 'BARU');
    expect(c.frame).toBeNull();
  });

  it('batal balas kembali memotret layar saat ini', () => {
    expect(cancelReply(replyTo({ text: 'a', frame: null }, quote, 'LAMA'), () => 'BARU')).toEqual({ text: 'a', frame: 'BARU' });
    expect(cancelReply(replyTo(emptyComposer, quote, 'LAMA'), () => 'BARU')).toEqual({ text: '', frame: null });
  });
});

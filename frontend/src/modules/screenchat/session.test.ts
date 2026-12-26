import { beforeEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';

const call = vi.fn();
vi.mock('../../lib/ipc', () => ({ call: (...a: unknown[]) => call(...a), onEvent: () => () => {} }));

import { applyAnswer, cancel, chat, discardFrame, mark, newConversation, replyToMessage, summarize, resetChat, send, setText, viewFrame } from './session';

const flush = () => new Promise((r) => setTimeout(r));
const sent = () => call.mock.calls.filter((c) => c[0] === 'screenchat.send');
const pending = () => get(chat).pendingId!;

function ask(text: string, frame: string | null = 'F1') {
  setText(text, () => frame);
  send();
}

beforeEach(() => {
  resetChat();
  call.mockReset();
  call.mockResolvedValue({ conversationId: 'c1' });
});

describe('tandai momen', () => {
  const marks = () => call.mock.calls.filter((c) => c[0] === 'screenchat.mark');

  it('memotret layar saat ini tanpa mengetik dan tanpa bertanya', async () => {
    mark(() => 'SLIDE');
    await flush();
    expect(marks()[0][1]).toEqual({ conversationId: '', note: '', image: 'SLIDE' });
    expect(sent()).toHaveLength(0);
    expect(get(chat).messages).toMatchObject([{ role: 'moment', text: '', frame: 'SLIDE' }]);
    expect(get(chat).conversationId).toBe('c1');
  });

  it('memakai teks sebagai catatan dan frame yang sudah dibekukan', () => {
    setText('cek cache', () => 'BEKU');
    mark(() => 'BARU');
    expect(marks()[0][1]).toMatchObject({ note: 'cek cache', image: 'BEKU' });
    expect(get(chat).composer).toEqual({ text: '', frame: null });
  });

  it('tanpa layar dan tanpa catatan tidak melakukan apa pun', () => {
    mark(() => null);
    expect(call).not.toHaveBeenCalled();
  });

  it('tidak membuat dua folder saat percakapan belum punya id', async () => {
    mark(() => 'A');
    mark(() => 'B');
    ask('tanya');
    expect(call).toHaveBeenCalledTimes(1);
    await flush();
    mark(() => 'B');
    expect(marks()[1][1]).toMatchObject({ conversationId: 'c1' });
  });

  it('menandai saat jawaban mengalir tidak merusak jawaban', async () => {
    ask('satu');
    await flush();
    const id = pending();
    mark(() => 'S2');
    applyAnswer({ requestId: id, text: 'jawaban', done: true, error: '' });
    expect(get(chat).messages.map((m) => [m.role, m.text])).toEqual([['user', 'satu'], ['ai', 'jawaban'], ['moment', '']]);
  });

  it('gagal menandai menampilkan error dan mengembalikan catatan', async () => {
    call.mockRejectedValue(new Error('disk penuh'));
    setText('penting', () => 'F');
    mark(() => null);
    await flush();
    expect(get(chat).messages[0].error).toBe('disk penuh');
    expect(get(chat).composer).toEqual({ text: 'penting', frame: 'F' });
  });

  it('momen bisa dibalas dengan frame-nya', async () => {
    mark(() => 'SLIDE');
    await flush();
    replyToMessage(0);
    setText('ini apa?', () => 'BARU');
    send();
    expect(sent()[0][1]).toMatchObject({ image: 'SLIDE', question: 'Membalas momen yang kutandai: "(tanpa catatan)"\n\nini apa?' });
  });
});

describe('rangkum', () => {
  it('meminta rangkuman dan menampilkannya tanpa baris gambar', async () => {
    mark(() => 'S');
    await flush();
    summarize();
    const id = pending();
    expect(call).toHaveBeenCalledWith('screenchat.summarize', { requestId: id, conversationId: 'c1' });
    applyAnswer({ requestId: id, text: '# Ringkasan\n\n![](frame-001.jpg)\n\nCache.', done: true, error: '' });
    expect(get(chat).messages[1].text).toBe('# Ringkasan\n\nCache.');
    expect(get(chat).pendingId).toBeNull();
  });

  it('gagal merangkum tidak mengisi kotak ketik', async () => {
    mark(() => 'S');
    await flush();
    summarize();
    applyAnswer({ requestId: pending(), text: '', done: true, error: 'gagal' });
    expect(get(chat).composer.text).toBe('');
    expect(get(chat).messages[1].error).toBe('gagal');
  });

  it('tidak jalan sebelum ada percakapan', () => {
    summarize();
    expect(call).not.toHaveBeenCalled();
  });
});

describe('chat', () => {
  it('send memindahkan pertanyaan ke percakapan', async () => {
    ask('apa ini?');
    const s = get(chat);
    expect(s.composer).toEqual({ text: '', frame: null });
    expect(s.viewing).toBe('F1');
    expect(s.messages).toEqual([
      { role: 'user', text: 'apa ini?', frame: 'F1' },
      { role: 'ai', text: '', id: s.pendingId },
    ]);
    expect(sent()[0][1]).toEqual({ requestId: s.pendingId, conversationId: '', question: 'apa ini?', image: 'F1' });
    await flush();
    expect(get(chat).conversationId).toBe('c1');
  });

  it('hanya satu pertanyaan berjalan', () => {
    ask('satu');
    ask('dua');
    expect(sent()).toHaveLength(1);
    expect(get(chat).composer.text).toBe('dua');
  });

  it('jawaban kumulatif menggantikan teks; requestId lain diabaikan', () => {
    ask('satu');
    const id = pending();
    applyAnswer({ requestId: 'lain', text: 'x', done: true, error: '' });
    applyAnswer({ requestId: id, text: 'Hal', done: false, error: '' });
    applyAnswer({ requestId: id, text: 'Halo', done: false, error: '' });
    expect(get(chat).messages[1].text).toBe('Halo');
    applyAnswer({ requestId: id, text: 'Halo!', done: true, error: '' });
    expect(get(chat).messages[1].text).toBe('Halo!');
    expect(get(chat).pendingId).toBeNull();
  });

  it('error mengembalikan teks dan frame untuk dikirim ulang', async () => {
    ask('satu');
    await flush();
    applyAnswer({ requestId: pending(), text: '', done: true, error: 'Not logged in' });
    expect(get(chat).messages[1].error).toBe('Not logged in');
    expect(get(chat).composer).toEqual({ text: 'satu', frame: 'F1' });
    send();
    expect(sent()[1][1]).toMatchObject({ question: 'satu', image: 'F1', conversationId: 'c1' });
  });

  it('error tidak menimpa ketikan baru', () => {
    ask('satu');
    setText('ketikan baru', () => 'F2');
    applyAnswer({ requestId: pending(), text: '', done: true, error: 'gagal' });
    expect(get(chat).composer).toEqual({ text: 'ketikan baru', frame: 'F2' });
  });

  it('call yang reject diperlakukan sebagai error', async () => {
    call.mockRejectedValue(new Error('daemon mati'));
    ask('satu');
    await flush();
    expect(get(chat).pendingId).toBeNull();
    expect(get(chat).messages[1].error).toBe('daemon mati');
    expect(get(chat).composer.text).toBe('satu');
  });

  it('batal langsung melepas pertanyaan walau daemon tidak membalas', () => {
    ask('satu');
    const id = pending();
    cancel();
    expect(call).toHaveBeenCalledWith('screenchat.cancel', { requestId: id });
    expect(get(chat).pendingId).toBeNull();
    expect(get(chat).messages[1].error).toBe('dibatalkan');
  });

  it('mengetik menutup frame lama yang sedang dilihat', () => {
    viewFrame('LAMA');
    setText('a', () => 'BARU');
    expect(get(chat).viewing).toBeNull();
    discardFrame();
    expect(get(chat).composer.frame).toBeNull();
  });

  it('percakapan yang foldernya hilang dimulai baru', async () => {
    ask('satu');
    await flush();
    applyAnswer({ requestId: pending(), text: 'ok', done: true, error: '' });
    call.mockRejectedValueOnce(new Error('percakapan tidak ditemukan (kode -32002)'));
    ask('dua');
    await flush();
    expect(get(chat).conversationId).toBe('');
  });

  it('percakapan baru mengosongkan riwayat, kecuali saat menunggu jawaban', async () => {
    ask('satu');
    await flush();
    newConversation();
    expect(get(chat).messages).toHaveLength(2);
    applyAnswer({ requestId: pending(), text: 'ok', done: true, error: '' });
    newConversation();
    expect(get(chat)).toMatchObject({ conversationId: '', messages: [], viewing: null });
  });

  it('balas mengirim kutipan dan frame pesan itu, bukan potret baru', async () => {
    ask('apa ini?', 'SLIDE1');
    await flush();
    applyAnswer({ requestId: pending(), text: 'Itu cache.', done: true, error: '' });
    replyToMessage(1); // balas jawaban AI
    setText('contohnya?', () => 'SLIDE2');
    send();
    expect(sent()[1][1]).toMatchObject({
      image: 'SLIDE1',
      question: 'Membalas jawabanmu: "Itu cache."\n\ncontohnya?',
    });
    expect(get(chat).messages[2]).toEqual({ role: 'user', text: 'contohnya?', frame: 'SLIDE1', reply: { role: 'ai', text: 'Itu cache.' } });
  });

  it('kutipan panjang dipotong dan bertahan saat kirim gagal', async () => {
    ask('x'.repeat(900));
    await flush();
    applyAnswer({ requestId: pending(), text: 'ok', done: true, error: '' });
    replyToMessage(0);
    setText('lanjut', () => null);
    send();
    expect((sent()[1][1] as { question: string }).question).toBe(`Membalas pertanyaanku: "${'x'.repeat(500)}…"\n\nlanjut`);
    applyAnswer({ requestId: pending(), text: '', done: true, error: 'gagal' });
    expect(get(chat).composer).toMatchObject({ text: 'lanjut', frame: 'F1', reply: { role: 'user' } });
  });

  it('state bertahan setelah pelanggan dilepas', () => {
    const off = chat.subscribe(() => {});
    ask('satu');
    off();
    expect(get(chat).messages).toHaveLength(2);
  });
});

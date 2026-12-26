// State percakapan Chat Layar. Sengaja di tingkat modul agar tidak hilang saat
// pane di-unmount (mis. ganti workspace di tengah training).
import { get, writable } from 'svelte/store';
import { call, onEvent } from '../../lib/ipc';
import { cancelReply, discard, emptyComposer, onText, recapture, replyTo, type Composer, type Quote } from './composer';

export interface Message {
  role: 'user' | 'ai' | 'moment';
  text: string;
  id?: string; // jawaban AI: requestId; momen: id lokal
  summary?: boolean;
  frame?: string;
  error?: string;
  reply?: Quote;
}

export interface ChatState {
  conversationId: string;
  messages: Message[];
  pendingId: string | null;
  composer: Composer;
  viewing: string | null; // frame terdahulu yang sedang dilihat di panel frame
  marking: boolean; // momen sedang disimpan
}

export interface AnswerEvent {
  requestId: string;
  text: string;
  done: boolean;
  error: string;
}

const initial = (): ChatState => ({ conversationId: '', messages: [], pendingId: null, composer: emptyComposer, viewing: null, marking: false });

export const chat = writable<ChatState>(initial());
export const resetChat = () => chat.set(initial());

type Capture = () => string | null;

export const setText = (text: string, capture: Capture) =>
  chat.update((s) => ({ ...s, viewing: null, composer: onText(s.composer, text, capture) }));
export const recaptureFrame = (capture: Capture) =>
  chat.update((s) => ({ ...s, viewing: null, composer: recapture(s.composer, capture) }));
export const discardFrame = () => chat.update((s) => ({ ...s, composer: discard(s.composer) }));
export const viewFrame = (frame: string) => chat.update((s) => ({ ...s, viewing: frame }));

/** Buang riwayat; pertanyaan berikutnya memakai sesi dan folder catatan baru. */
export function newConversation(): void {
  const s = get(chat);
  if (!s.pendingId && !s.marking) resetChat();
}

const QUOTE_MAX = 500;

/** Balas pesan ke-index: pertanyaan berikutnya membawa kutipan dan frame giliran itu. */
export function replyToMessage(index: number): void {
  chat.update((s) => {
    const m = s.messages[index];
    const quoted = m?.text || (m?.role === 'moment' ? '(tanpa catatan)' : '');
    if (!quoted) return s;
    // Jawaban AI memakai frame pertanyaan tepat sebelumnya.
    const frame = (m.role === 'ai' ? s.messages[index - 1]?.frame : m.frame) ?? null;
    const text = quoted.length > QUOTE_MAX ? quoted.slice(0, QUOTE_MAX) + '…' : quoted;
    return { ...s, viewing: null, composer: replyTo(s.composer, { role: m.role, text }, frame) };
  });
}

export const stopReply = (capture: Capture) =>
  chat.update((s) => ({ ...s, viewing: null, composer: cancelReply(s.composer, capture) }));

/** Teks yang dikirim ke AI; kutipan disertakan agar jelas pesan mana yang dimaksud. */
const quoteLabel = { ai: 'jawabanmu', user: 'pertanyaanku', moment: 'momen yang kutandai' };
const prompt = (question: string, q?: Quote) => (q ? `Membalas ${quoteLabel[q.role]}: "${q.text}"\n\n${question}` : question);

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e));
// Dua permintaan tanpa conversationId akan membuat dua folder catatan.
const creatingConversation = (s: ChatState) => !s.conversationId && (s.marking || !!s.pendingId);

export function send(): void {
  const s = get(chat);
  const question = s.composer.text.trim();
  if (!question || s.pendingId || creatingConversation(s)) return;
  const requestId = crypto.randomUUID();
  const { frame, reply } = s.composer;
  chat.set({
    ...s,
    pendingId: requestId,
    composer: emptyComposer,
    viewing: frame,
    messages: [...s.messages, { role: 'user', text: question, ...(frame ? { frame } : {}), ...(reply ? { reply } : {}) }, { role: 'ai', text: '', id: requestId }],
  });
  call<{ conversationId: string }>('screenchat.send', {
    requestId,
    conversationId: s.conversationId,
    question: prompt(question, reply),
    image: frame ?? '',
  }).then(
    (r) => chat.update((c) => ({ ...c, conversationId: r.conversationId })),
    (e) => {
      const error = errorText(e);
      if (error.includes('percakapan tidak ditemukan')) chat.update((c) => ({ ...c, conversationId: '' }));
      applyAnswer({ requestId, text: '', done: true, error });
    },
  );
}

/** Simpan frame dan catatan tanpa bertanya. */
export function mark(capture: Capture): void {
  const s = get(chat);
  if (s.marking || creatingConversation(s)) return;
  const { composer } = s;
  const note = composer.text.trim();
  // Saat sudah mengetik, frame yang dibekukan (atau yang sengaja dibuang) dihormati.
  const frame = composer.text ? composer.frame : (composer.frame ?? capture());
  if (!note && !frame) return;
  const id = crypto.randomUUID();
  chat.set({
    ...s,
    marking: true,
    composer: emptyComposer,
    viewing: frame,
    messages: [...s.messages, { role: 'moment', text: note, id, ...(frame ? { frame } : {}) }],
  });
  call<{ conversationId: string }>('screenchat.mark', { conversationId: s.conversationId, note, image: frame ?? '' }).then(
    (r) => chat.update((c) => ({ ...c, marking: false, conversationId: r.conversationId })),
    (e) =>
      chat.update((c) => ({
        ...c,
        marking: false,
        composer: c.composer.text === '' && !c.composer.reply ? { text: note, frame } : c.composer,
        messages: c.messages.map((m) => (m.id === id ? { ...m, error: errorText(e) } : m)),
      })),
  );
}

/** Minta AI menyusun rangkuman dari catatan percakapan ini. */
export function summarize(): void {
  const s = get(chat);
  if (!s.conversationId || s.pendingId || s.marking) return;
  const requestId = crypto.randomUUID();
  chat.set({ ...s, pendingId: requestId, messages: [...s.messages, { role: 'ai', text: '', id: requestId, summary: true }] });
  call('screenchat.summarize', { requestId, conversationId: s.conversationId }).catch((e) =>
    applyAnswer({ requestId, text: '', done: true, error: errorText(e) }),
  );
}

// Slide di rangkuman hanya bisa tampil di berkasnya; di chat barisnya dibuang.
const withoutSlides = (md: string) => md.replace(/^[ \t]*!\[[^\]]*\]\(frame-\d+\.jpg\)[ \t]*\r?\n?/gm, '').replace(/\n{3,}/g, '\n\n');

export function applyAnswer(a: AnswerEvent): void {
  chat.update((s) => {
    if (a.requestId !== s.pendingId) return s;
    const messages = s.messages.slice();
    // Dicari lewat id: momen bisa ditandai saat jawaban masih mengalir.
    const i = messages.findIndex((m) => m.id === a.requestId);
    if (i < 0) return s;
    const answer = messages[i];
    const text = a.text ? (answer.summary ? withoutSlides(a.text) : a.text) : answer.text;
    messages[i] = { ...answer, text, ...(a.error ? { error: a.error } : {}) };
    let composer = s.composer;
    // Gagal: kembalikan pertanyaan untuk dikirim ulang, kecuali pengguna sudah mengetik yang baru.
    if (a.error && !answer.summary && composer.text === '' && !composer.reply) {
      const q = messages[i - 1];
      composer = { text: q.text, frame: q.frame ?? null, ...(q.reply ? { reply: q.reply } : {}) };
    }
    return { ...s, messages, composer, pendingId: a.done ? null : s.pendingId, viewing: composer === s.composer ? s.viewing : null };
  });
}

/** Lepas di sisi UI saat itu juga, supaya tidak macet bila daemon tidak membalas. */
export function cancel(): void {
  const id = get(chat).pendingId;
  if (!id) return;
  call('screenchat.cancel', { requestId: id }).catch(() => {});
  applyAnswer({ requestId: id, text: '', done: true, error: 'dibatalkan' });
}

onEvent('screenchat.', (_topic, payload) => applyAnswer(payload as AnswerEvent));

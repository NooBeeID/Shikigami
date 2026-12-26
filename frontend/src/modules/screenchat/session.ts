// State percakapan Chat Layar. Sengaja di tingkat modul agar tidak hilang saat
// pane di-unmount (mis. ganti workspace di tengah training).
import { get, writable } from 'svelte/store';
import { call, onEvent } from '../../lib/ipc';
import { discard, emptyComposer, onText, recapture, type Composer } from './composer';

export interface Message {
  role: 'user' | 'ai';
  text: string;
  frame?: string;
  error?: string;
}

export interface ChatState {
  conversationId: string;
  messages: Message[];
  pendingId: string | null;
  composer: Composer;
  viewing: string | null; // frame terdahulu yang sedang dilihat di panel frame
}

export interface AnswerEvent {
  requestId: string;
  text: string;
  done: boolean;
  error: string;
}

const initial = (): ChatState => ({ conversationId: '', messages: [], pendingId: null, composer: emptyComposer, viewing: null });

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
  if (!get(chat).pendingId) resetChat();
}

export function send(): void {
  const s = get(chat);
  const question = s.composer.text.trim();
  if (!question || s.pendingId) return;
  const requestId = crypto.randomUUID();
  const frame = s.composer.frame;
  chat.set({
    ...s,
    pendingId: requestId,
    composer: emptyComposer,
    viewing: frame,
    messages: [...s.messages, { role: 'user', text: question, ...(frame ? { frame } : {}) }, { role: 'ai', text: '' }],
  });
  call<{ conversationId: string }>('screenchat.send', {
    requestId,
    conversationId: s.conversationId,
    question,
    image: frame ?? '',
  }).then(
    (r) => chat.update((c) => ({ ...c, conversationId: r.conversationId })),
    (e) => {
      const error = e instanceof Error ? e.message : String(e);
      if (error.includes('percakapan tidak ditemukan')) chat.update((c) => ({ ...c, conversationId: '' }));
      applyAnswer({ requestId, text: '', done: true, error });
    },
  );
}

export function applyAnswer(a: AnswerEvent): void {
  chat.update((s) => {
    if (a.requestId !== s.pendingId) return s;
    const messages = s.messages.slice();
    const i = messages.length - 1;
    messages[i] = { ...messages[i], text: a.text || messages[i].text, ...(a.error ? { error: a.error } : {}) };
    let composer = s.composer;
    // Gagal: kembalikan pertanyaan untuk dikirim ulang, kecuali pengguna sudah mengetik yang baru.
    if (a.error && composer.text === '') composer = { text: messages[i - 1].text, frame: messages[i - 1].frame ?? null };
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

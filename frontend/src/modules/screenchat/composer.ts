// Kotak ketik dan frame yang dibekukan bersamanya. Fungsi murni.

export interface Quote {
  role: 'user' | 'ai' | 'moment';
  text: string;
}

export interface Composer {
  text: string;
  frame: string | null;
  reply?: Quote; // pesan yang sedang dibalas; frame mengikuti pesan itu
}

export const emptyComposer: Composer = { text: '', frame: null };

type Capture = () => string | null;

/** Frame dibekukan saat mulai mengetik; mengosongkan kotak membuangnya. */
export function onText(c: Composer, text: string, capture: Capture): Composer {
  // Saat membalas, layar tidak dipotret ulang: konteksnya frame pesan yang dibalas.
  if (c.reply) return { ...c, text };
  if (text === '') return { text, frame: null };
  // Frame hasil "Ambil ulang" sebelum mengetik dipertahankan.
  if (c.text === '') return { text, frame: c.frame ?? capture() };
  return { ...c, text };
}

export function recapture(c: Composer, capture: Capture): Composer {
  return { ...c, frame: capture() };
}

export function replyTo(c: Composer, reply: Quote, frame: string | null): Composer {
  return { text: c.text, frame, reply };
}

export function cancelReply(c: Composer, capture: Capture): Composer {
  return { text: c.text, frame: c.text === '' ? null : capture() };
}

export function discard(c: Composer): Composer {
  return { ...c, frame: null };
}

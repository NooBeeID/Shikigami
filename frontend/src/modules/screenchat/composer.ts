// Kotak ketik dan frame yang dibekukan bersamanya. Fungsi murni.

export interface Composer {
  text: string;
  frame: string | null;
}

export const emptyComposer: Composer = { text: '', frame: null };

type Capture = () => string | null;

/** Frame dibekukan saat mulai mengetik; mengosongkan kotak membuangnya. */
export function onText(c: Composer, text: string, capture: Capture): Composer {
  if (text === '') return { text, frame: null };
  // Frame hasil "Ambil ulang" sebelum mengetik dipertahankan.
  if (c.text === '') return { text, frame: c.frame ?? capture() };
  return { text, frame: c.frame };
}

export function recapture(c: Composer, capture: Capture): Composer {
  return { ...c, frame: capture() };
}

export function discard(c: Composer): Composer {
  return { ...c, frame: null };
}

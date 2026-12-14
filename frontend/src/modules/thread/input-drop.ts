// Jembatan untuk menyisipkan teks (path file yang di-drop) ke kolom pesan thread
// dari luar komponen; padanan registerTerminalPaste untuk terminal.
const inserters = new Map<string, (text: string) => boolean>();

export function registerThreadInputDrop(threadId: string, fn: (text: string) => boolean): () => void {
  inserters.set(threadId, fn);
  return () => {
    if (inserters.get(threadId) === fn) inserters.delete(threadId);
  };
}

// false bila input thread itu tidak terpasang atau tidak bisa menerima (mis. thread ditutup).
export function dropToThreadInput(threadId: string, text: string): boolean {
  return inserters.get(threadId)?.(text) ?? false;
}

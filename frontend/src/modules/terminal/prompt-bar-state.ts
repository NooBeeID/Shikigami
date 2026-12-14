// Sesi yang prompt bar-nya sedang terbuka; bertahan saat TerminalTab dipasang ulang
// (pindah tab/pane). Default: tertutup.
const open = new Set<string>();

export function isPromptBarOpen(sessionId: string): boolean {
  return open.has(sessionId);
}

export function setPromptBarOpen(sessionId: string, v: boolean): void {
  if (v) open.add(sessionId);
  else open.delete(sessionId);
}

/** Pisahkan teks bar menjadi bentuk yang dikirim ke PTY: tanpa newline di ujung, \r\n -> \n. */
export function normalizePromptText(text: string): string {
  return text.replace(/\r\n?/g, '\n').replace(/\n+$/g, '');
}

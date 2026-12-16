import { vaultQuery, type VaultQuery } from './mention';

const MAX_LEN = 200;

/**
 * Bayangan baris yang sedang diketik user di terminal (PTY). Program di dalam terminal
 * (Claude Code dsb.) memegang buffer input sebenarnya, jadi ini hanya perkiraan konservatif:
 * setiap urutan yang tak bisa dilacak dengan pasti (escape/panah/Home/End/Tab/Ctrl-*, Enter)
 * mereset bayangan. Akibat terburuk: popup tidak muncul (tidak pernah mengubah apa yang dikirim).
 */
export class LineTracker {
  private buf = '';

  get text(): string {
    return this.buf;
  }

  reset(): void {
    this.buf = '';
  }

  feed(data: string): void {
    if (data.startsWith('\x1b')) {
      // panah, Home/End, bracketed paste, dsb: posisi kursor/isi tak lagi pasti
      this.reset();
      return;
    }
    for (const ch of data) {
      if (ch === '\x7f' || ch === '\b') {
        this.buf = Array.from(this.buf).slice(0, -1).join('');
      } else if (ch < ' ' || ch === '\x7f') {
        this.reset(); // Enter, Tab, Ctrl-*, dll
      } else {
        this.buf += ch;
        if (this.buf.length > MAX_LEN) this.buf = this.buf.slice(-MAX_LEN);
      }
    }
  }

  /** Rujukan @Vault/xxx / @Kekkai/xxx di ujung baris, atau null. */
  query(): VaultQuery | null {
    return vaultQuery(this.buf, this.buf.length);
  }
}

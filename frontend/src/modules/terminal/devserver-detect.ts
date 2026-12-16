// Parser URL dev server lokal dari output terminal.
// Berkas ini murni (tanpa impor) dan throttled: push hanya concat + jadwalkan satu timer.

const DEFAULT_FLUSH_MS = 300;
const DEFAULT_MAX_BUFFER = 4096;
const TAIL_KEEP = 256;

const OSC_RE = /\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g;
const CSI_RE = /\x1b\[[0-?]*[ -/]*[@-~]/g;
const ESC2_RE = /\x1b[^[\]]/g;

const URL_SRC =
  "\\bhttps?:\\/\\/(?:localhost|127\\.0\\.0\\.1|\\[::1\\]|0\\.0\\.0\\.0):(\\d{1,5})(?:[^\\s\"'<>`]*)";

export type DetectedUrl = string;

export function stripAnsi(s: string): string {
  return s.replace(OSC_RE, '').replace(CSI_RE, '').replace(ESC2_RE, '');
}

function count(s: string, ch: string): number {
  let n = 0;
  for (let i = 0; i < s.length; i++) if (s[i] === ch) n++;
  return n;
}

/** Murni: tidak menyetrip ANSI; caller memanggil stripAnsi lebih dulu. */
export function extractLocalUrls(text: string): DetectedUrl[] {
  const out = new Set<string>();
  const re = new RegExp(URL_SRC, 'gi');
  for (const m of text.matchAll(re)) {
    let s = m[0];
    const port = Number(m[1]);
    if (!(port >= 1 && port <= 65535)) continue;
    for (;;) {
      const last = s[s.length - 1];
      if (last === undefined) break;
      if ('.,;:!?\'"'.includes(last)) {
        s = s.slice(0, -1);
      } else if (last === ')' && count(s, ')') > count(s, '(')) {
        s = s.slice(0, -1);
      } else if (last === ']' && count(s, ']') > count(s, '[')) {
        s = s.slice(0, -1);
      } else if (last === '}' && count(s, '}') > count(s, '{')) {
        s = s.slice(0, -1);
      } else break;
    }
    const idx = s.indexOf('://');
    const rest = s.slice(idx + 3);
    const pathStart = rest.search(/[/?#]/);
    const hostPort = pathStart === -1 ? rest : rest.slice(0, pathStart);
    const path = pathStart === -1 ? '' : rest.slice(pathStart);
    let hp = hostPort.toLowerCase();
    if (hp.startsWith('0.0.0.0:')) hp = 'localhost' + hp.slice(7);
    out.add(s.slice(0, idx).toLowerCase() + '://' + hp + path);
  }
  return [...out];
}

export interface DevServerDetector {
  push(chunk: string): void;
  dismiss(url: DetectedUrl): void;
  reset(): void;
  dispose(): void;
}

export function createDevServerDetector(opts: {
  onDetect: (url: DetectedUrl) => void;
  flushMs?: number;
  maxBuffer?: number;
}): DevServerDetector {
  let buf = '';
  let timer: ReturnType<typeof setTimeout> | null = null;
  let disposed = false;
  const offered = new Set<string>();
  const flushMs = opts.flushMs ?? DEFAULT_FLUSH_MS;
  const maxBuffer = opts.maxBuffer ?? DEFAULT_MAX_BUFFER;

  function flush(): void {
    timer = null;
    if (disposed) return;
    const urls = extractLocalUrls(stripAnsi(buf));
    buf = buf.length > TAIL_KEEP ? buf.slice(buf.length - TAIL_KEEP) : buf;
    for (const url of urls) {
      if (disposed) return;
      if (offered.has(url)) continue;
      offered.add(url);
      opts.onDetect(url);
    }
  }

  function push(chunk: string): void {
    if (disposed || !chunk) return;
    buf += chunk;
    if (buf.length > maxBuffer) buf = buf.slice(buf.length - maxBuffer);
    if (timer === null) timer = setTimeout(flush, flushMs);
  }

  function dismiss(url: DetectedUrl): void {
    offered.add(extractLocalUrls(url)[0] ?? url);
  }

  function reset(): void {
    buf = '';
    offered.clear();
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  }

  function dispose(): void {
    disposed = true;
    if (timer !== null) clearTimeout(timer);
    timer = null;
    buf = '';
    offered.clear();
  }

  return { push, dismiss, reset, dispose };
}

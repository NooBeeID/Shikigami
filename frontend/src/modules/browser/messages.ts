export type NavMessage = { src: 'shikigami-browser'; sessionId: string; type: 'nav'; url: string; title: string };

type Handler = (m: { sessionId: string; type: string; data: unknown }) => void;
const browserHandlers = new Set<Handler>();

function verify(
  ev: MessageEvent,
  o: { sessionId: string | undefined; proxyOrigin: string | undefined; source: Window | null | undefined },
): { sessionId: string; type: string; data: Record<string, unknown> } | null {
  if (!o.sessionId || !o.proxyOrigin) return null;
  if (ev.origin !== o.proxyOrigin) return null;
  if (o.source && ev.source !== o.source) return null;
  const data = ev.data as Record<string, unknown> | null;
  if (!data || typeof data !== 'object') return null;
  if (data.src !== 'shikigami-browser') return null;
  if (data.sessionId !== o.sessionId) return null;
  if (typeof data.type !== 'string') return null;
  return { sessionId: o.sessionId, type: data.type, data };
}

function proxyToOrigin(url: string, proxyOrigin: string, sessionId: string): string | null {
  let result = url;
  try {
    const u = new URL(url);
    if (u.origin === proxyOrigin) {
      const prefix = `/p/${sessionId}/`;
      if (!u.pathname.startsWith(prefix)) return null;
      const remain = u.pathname.slice(prefix.length);
      const slash = remain.indexOf('/');
      const seg = slash === -1 ? remain : remain.slice(0, slash);
      const rest = slash === -1 ? '/' : remain.slice(slash);
      if (!seg) return null;
      const https = seg.startsWith('https~');
      const host = https ? seg.slice(6) : seg;
      if (!host) return null;
      result = `${https ? 'https' : 'http'}://${host}${rest}${u.search}${u.hash}`;
    }
    const p = new URL(result).protocol;
    return p === 'http:' || p === 'https:' ? result : null;
  } catch {
    return null;
  }
}

export function onBrowserMessage(handler: Handler): () => void {
  const wrapped: Handler = (m) => {
    try { handler(m); } catch { /* galat satu handler tidak boleh mengganggu yang lain */ }
  };
  browserHandlers.add(wrapped);
  return () => { browserHandlers.delete(wrapped); };
}

export function subscribeNav(opts: {
  getSessionId: () => string | undefined;
  getProxyOrigin: () => string | undefined;
  getSource?: () => Window | null | undefined;
  onNav: (m: { url: string; title: string }) => void;
}): () => void {
  let active = true;
  const listener = (ev: MessageEvent) => {
    const v = verify(ev, {
      sessionId: opts.getSessionId(),
      proxyOrigin: opts.getProxyOrigin(),
      source: opts.getSource?.(),
    });
    if (!v) return;
    for (const h of [...browserHandlers]) h({ sessionId: v.sessionId, type: v.type, data: v.data });
    if (v.type !== 'nav') return;
    if (typeof v.data.url !== 'string') return;
    const url = proxyToOrigin(v.data.url, opts.getProxyOrigin() as string, v.sessionId);
    if (url === null) return;
    const title = typeof v.data.title === 'string' ? v.data.title.slice(0, 200) : '';
    opts.onNav({ url, title });
  };
  window.addEventListener('message', listener);
  return () => {
    if (!active) return;
    active = false;
    window.removeEventListener('message', listener);
  };
}

import { get } from 'svelte/store';
import { layout } from '../../lib/stores/layout';
import { findTab } from '../layout/model';
import { showToast } from '../openfolder/toast-store';
import { hostOf } from './client';

const LOCAL_HOSTS = new Set(['localhost', '127.0.0.1', '[::1]']);

// Normalisasi input URL. Mengembalikan null bila tidak valid / skema tidak diizinkan.
export function normalizeUrl(input: string): string | null {
  const s = input.trim();
  if (!s || /\s/.test(s)) return null;

  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(s)) {
    try {
      const u = new URL(s);
      if (u.protocol !== 'http:' && u.protocol !== 'https:') return null;
      if (!u.hostname) return null;
      return u.href;
    } catch {
      return null;
    }
  }

  const m = /^[a-z][a-z0-9+.-]*:(.*)$/i.exec(s);
  if (m && !/^\d+(\/|\?|#|$)/.test(m[1])) return null;

  let hostPart = s.split(/[/?#]/, 1)[0];
  const at = hostPart.lastIndexOf('@');
  if (at >= 0) hostPart = hostPart.slice(at + 1);
  let hostname = hostPart;
  let port = '';
  const pm = /^(.*?)(:\d+)$/.exec(hostPart);
  if (pm) {
    hostname = pm[1];
    port = pm[2];
  }
  const scheme = LOCAL_HOSTS.has(hostname.toLowerCase()) || port ? 'http://' : 'https://';

  try {
    const u = new URL(scheme + s);
    if (!u.hostname) return null;
    return u.href;
  } catch {
    return null;
  }
}

// Kunci dedupe: URL ternormalisasi tanpa fragment, tanpa '/' penutup bila path kosong.
export function dedupeKey(url: string): string | null {
  const n = normalizeUrl(url);
  if (n === null) return null;
  const u = new URL(n);
  return u.origin + (u.pathname === '/' ? '' : u.pathname) + u.search;
}

export function findBrowserTab(url: string): { paneId: string; tabId: string } | null {
  const k = dedupeKey(url);
  if (k === null) return null;
  const hit = findTab(get(layout), (t) => t.kind === 'browser' && !!t.url && dedupeKey(t.url) === k);
  return hit ? { paneId: hit.pane.id, tabId: hit.tab.id } : null;
}

export function openBrowserTab(url: string, opts?: { workspaceId?: string; projectId?: string }): string | null {
  const n = normalizeUrl(url);
  if (n === null) {
    showToast('URL tidak valid: ' + url, 'error');
    return null;
  }
  const hit = findBrowserTab(n);
  if (hit) {
    layout.activateTab(hit.paneId, hit.tabId);
    layout.setFocus(hit.paneId);
    return hit.paneId;
  }
  const leaf: { kind: 'browser'; url: string; title: string; workspaceId?: string; projectId?: string } = {
    kind: 'browser',
    url: n,
    title: hostOf(n) || 'Browser',
  };
  if (opts?.workspaceId) leaf.workspaceId = opts.workspaceId;
  if (opts?.projectId) leaf.projectId = opts.projectId;
  return layout.openPane(leaf);
}

// Salin/tempel yang tahan konteks tidak aman. Di mode web lewat HTTP biasa (mis. Tailscale)
// navigator.clipboard tidak ada (bukan secure context), jadi jatuh ke execCommand('copy').

/** Salin teks. true bila berhasil. */
export async function copyText(text: string): Promise<boolean> {
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    /* ditolak: coba fallback */
  }
  return execCopy(text);
}

function execCopy(text: string): boolean {
  if (typeof document === 'undefined') return false;
  const prev = document.activeElement as HTMLElement | null;
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.setAttribute('readonly', '');
  ta.style.cssText = 'position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;pointer-events:none';
  document.body.appendChild(ta);
  let ok = false;
  try {
    ta.select();
    ta.setSelectionRange(0, text.length);
    ok = document.execCommand('copy');
  } catch {
    ok = false;
  } finally {
    ta.remove();
    try { prev?.focus?.({ preventScroll: true }); } catch { /* abaikan */ }
  }
  return ok;
}

/** Baca clipboard; null bila API tidak tersedia/ditolak. */
export async function readClipboardText(): Promise<string | null> {
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.readText) {
      return await navigator.clipboard.readText();
    }
  } catch {
    /* ditolak */
  }
  return null;
}

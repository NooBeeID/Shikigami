/** Ukuran frame: sisi terpanjang dijepit ke max, tanpa pernah membesarkan. */
export function fitSize(w: number, h: number, max = 1568): { width: number; height: number } {
  const scale = Math.min(1, max / Math.max(w, h));
  return { width: Math.round(w * scale), height: Math.round(h * scale) };
}

/** Potret video sebagai base64 JPEG (tanpa prefix data URL); null bila belum ada gambar. */
export function captureFrame(v: HTMLVideoElement | null): string | null {
  // Video terjeda menyimpan gambar lama; lebih baik tanpa frame daripada frame basi.
  if (!v || !v.videoWidth || !v.videoHeight || v.paused) return null;
  const { width, height } = fitSize(v.videoWidth, v.videoHeight);
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (!ctx) return null;
  ctx.drawImage(v, 0, 0, width, height);
  return canvas.toDataURL('image/jpeg', 0.85).split(',')[1] ?? null;
}

/** Chromium menjeda <video> yang dilepas dari DOM (tab disembunyikan); putar lagi. */
export function keepPlaying(v: HTMLVideoElement): void {
  if (v.paused && v.srcObject) void v.play()?.catch(() => {});
}

export const frameURL = (b64: string): string => `data:image/jpeg;base64,${b64}`;

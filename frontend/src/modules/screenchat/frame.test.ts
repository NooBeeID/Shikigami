import { describe, expect, it, vi } from 'vitest';
import { captureFrame, fitSize, keepPlaying } from './frame';

describe('fitSize', () => {
  it('mengecilkan sisi terpanjang menjadi 1568 px', () => {
    expect(fitSize(1920, 1080)).toEqual({ width: 1568, height: 882 });
    expect(fitSize(1080, 1920)).toEqual({ width: 882, height: 1568 });
  });
  it('tidak membesarkan', () => {
    expect(fitSize(800, 600)).toEqual({ width: 800, height: 600 });
  });
});

describe('keepPlaying', () => {
  it('memutar lagi video yang terjeda karena tab disembunyikan', () => {
    const play = vi.fn(() => Promise.resolve());
    keepPlaying({ paused: true, srcObject: {}, play } as unknown as HTMLVideoElement);
    expect(play).toHaveBeenCalledTimes(1);
  });
  it('tidak menyentuh video tanpa sumber atau yang sedang berjalan', () => {
    const play = vi.fn(() => Promise.resolve());
    keepPlaying({ paused: true, srcObject: null, play } as unknown as HTMLVideoElement);
    keepPlaying({ paused: false, srcObject: {}, play } as unknown as HTMLVideoElement);
    expect(play).not.toHaveBeenCalled();
  });
});

describe('captureFrame', () => {
  it('null bila video terjeda, supaya frame basi tidak terkirim', () => {
    expect(captureFrame({ videoWidth: 800, videoHeight: 600, paused: true } as HTMLVideoElement)).toBeNull();
  });
  it('null bila tidak ada video atau video belum punya gambar', () => {
    expect(captureFrame(null)).toBeNull();
    expect(captureFrame({ videoWidth: 0, videoHeight: 0 } as HTMLVideoElement)).toBeNull();
  });
});

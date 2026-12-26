import { describe, expect, it } from 'vitest';
import { captureFrame, fitSize } from './frame';

describe('fitSize', () => {
  it('mengecilkan sisi terpanjang menjadi 1568 px', () => {
    expect(fitSize(1920, 1080)).toEqual({ width: 1568, height: 882 });
    expect(fitSize(1080, 1920)).toEqual({ width: 882, height: 1568 });
  });
  it('tidak membesarkan', () => {
    expect(fitSize(800, 600)).toEqual({ width: 800, height: 600 });
  });
});

describe('captureFrame', () => {
  it('null bila tidak ada video atau video belum punya gambar', () => {
    expect(captureFrame(null)).toBeNull();
    expect(captureFrame({ videoWidth: 0, videoHeight: 0 } as HTMLVideoElement)).toBeNull();
  });
});

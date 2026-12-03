import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import QRCode from 'qrcode';
import { describe, expect, it } from 'vitest';
import { cropRect, fullRect, receiptLink, recently, type Pixels } from './qr';
import { decodeRGBA, useWasmBinary } from './qr.decode';

// The decoder the worker runs (qr.worker.ts), called directly. Node can't
// fetch the bundled file, so it gets the package's bytes.
const decodePixels = (px: Pixels) => decodeRGBA(px.data, px.width, px.height);
useWasmBinary(new Uint8Array(readFileSync(createRequire(import.meta.url).resolve('zxing-wasm/reader/zxing_reader.wasm'))));

// A synthetic link of a real receipt's length (no real receipt data).
const link = 'https://suf.purs.gov.rs/v/?vl=' + encodeURIComponent('A'.repeat(760) + '==');

function render(text: string, scale = 4): { data: Uint8ClampedArray<ArrayBuffer>; width: number; height: number } {
	const qr = QRCode.create(text, { errorCorrectionLevel: 'L' });
	const n = qr.modules.size;
	const quiet = 4;
	const size = (n + 2 * quiet) * scale;
	const data = new Uint8ClampedArray(size * size * 4).fill(255);
	for (let y = 0; y < n; y++) {
		for (let x = 0; x < n; x++) {
			if (!qr.modules.get(y, x)) continue;
			for (let dy = 0; dy < scale; dy++) {
				for (let dx = 0; dx < scale; dx++) {
					const i = (((y + quiet) * scale + dy) * size + (x + quiet) * scale + dx) * 4;
					data[i] = data[i + 1] = data[i + 2] = 0;
				}
			}
		}
	}

	return { data, width: size, height: size };
}

describe('receiptLink', () => {
	it('accepts only receipt verification links', () => {
		expect(receiptLink(`  ${link}\n`)).toBe(link);
		expect(receiptLink(link.replace('gov.rs/', 'gov.rs:443/'))).toBe(link);
		expect(receiptLink(link.replace('suf.purs.gov.rs', 'SUF.purs.gov.rs:443'))).toBe(link);
		for (const bad of [
			'http://suf.purs.gov.rs/v/?vl=A',
			'https://suf.purs.gov.rs.evil.com/v/?vl=A',
			'https://suf.purs.gov.rs/admin/?vl=A',
			'https://suf.purs.gov.rs/v/',
			'https://suf.purs.gov.rs:8443/v/?vl=A',
			'not a link'
		]) {
			expect(receiptLink(bad)).toBeNull();
		}
	});
});

describe('decodePixels', () => {
	it('reads a dense receipt QR code', async () => {
		expect(await decodePixels(render(link))).toBe(link);
	});

	it('reads an NBS IPS payment code, line breaks included', async () => {
		const ips = 'K:PR|V:01|C:1|R:845000000000000099|N:JP PRIMER\r\nGLAVNA 1|I:RSD3596,13|SF:189|S:UPLATA PO RAČUNU';
		expect(await decodePixels(render(ips))).toBe(ips);
	});

	it('finds nothing in a blank picture', async () => {
		expect(await decodePixels({ data: new Uint8ClampedArray(64 * 64 * 4).fill(255), width: 64, height: 64 })).toBeNull();
	});
});

describe('cropRect', () => {
	it('takes the centre square of 70% of the shorter side, scaled to at most 800 px', () => {
		expect(cropRect(1920, 1080)).toEqual({ sx: 582, sy: 162, sw: 756, sh: 756, dw: 756, dh: 756 });
		expect(cropRect(3840, 2160)).toEqual({ sx: 1164, sy: 324, sw: 1512, sh: 1512, dw: 800, dh: 800 });
		expect(cropRect(1080, 1920)).toEqual({ sx: 162, sy: 582, sw: 756, sh: 756, dw: 756, dh: 756 });
	});
});

describe('fullRect', () => {
	it('scales the whole frame down to 1280 px wide, never up', () => {
		expect(fullRect(1920, 1080)).toEqual({ sx: 0, sy: 0, sw: 1920, sh: 1080, dw: 1280, dh: 720 });
		expect(fullRect(640, 480)).toEqual({ sx: 0, sy: 0, sw: 640, sh: 480, dw: 640, dh: 480 });
	});
});

describe('recently', () => {
	it('reports a text seen again within the window', () => {
		let t = 0;
		const seen = recently(3000, () => t);
		expect(seen('a')).toBe(false);
		t = 1000;
		expect(seen('a')).toBe(true);
		expect(seen('b')).toBe(false);
		t = 5000;
		expect(seen('a')).toBe(false);
	});
});

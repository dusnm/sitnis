import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { describe, expect, it } from 'vitest';
import { decodeRGBA, useWasmBinary } from './qr.decode.ts';
import { exampleQR, exampleReceipt, verifyFields } from './verifyGuide.ts';

describe('the example receipt', () => {
	it('fits a till’s 40 columns', () => {
		for (const l of exampleReceipt) if ('text' in l) expect(l.text.length).toBeLessThanOrEqual(40);
	});

	it('marks every field the portal asks for', () => {
		const marked = new Set(exampleReceipt.flatMap((l) => ('field' in l && l.field ? [l.field] : [])));
		expect([...marked].sort()).toEqual(verifyFields.map((_, i) => i + 1));
	});
});

describe('the example QR code', () => {
	it('decodes to its link', async () => {
		// Draw the stored path (runs of dark modules) with a quiet zone and
		// read it with the decoder the scan page uses.
		useWasmBinary(new Uint8Array(readFileSync(createRequire(import.meta.url).resolve('zxing-wasm/reader/zxing_reader.wasm'))));

		const scale = 4;
		const quiet = 4;
		const size = (exampleQR.size + 2 * quiet) * scale;
		const data = new Uint8ClampedArray(size * size * 4).fill(255);
		for (const [, x, y, w] of exampleQR.path.matchAll(/M(\d+) (\d+)h(\d+)/g).map((m) => m.map(Number))) {
			for (let py = (y + quiet) * scale; py < (y + quiet + 1) * scale; py++) {
				for (let px = (x + quiet) * scale; px < (x + quiet + w) * scale; px++) {
					const i = (py * size + px) * 4;
					data[i] = data[i + 1] = data[i + 2] = 0;
				}
			}
		}

		expect(await decodeRGBA(data, size, size)).toBe(exampleQR.url);
	});
});

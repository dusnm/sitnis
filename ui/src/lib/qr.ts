// Reads receipt QR codes in the browser: from the camera or a photo. The
// browser's own BarcodeDetector is used when it has one; jsQR (loaded
// only then) otherwise.

/** The link in a receipt's QR code, as the API accepts it. */
export function receiptLink(text: string): string | null {
	const s = text.trim();
	let u: URL;
	try {
		u = new URL(s);
	} catch {
		return null;
	}

	if (u.protocol !== 'https:' || u.host !== 'suf.purs.gov.rs' || u.pathname !== '/v/' || !u.searchParams.get('vl')) {
		return null;
	}

	// The URL API drops a default port (…gov.rs:443, printed by some
	// issuers), so this is the canonical link the server stores.
	return `${u.origin}${u.pathname}${u.search}`;
}

export interface Pixels {
	data: Uint8ClampedArray<ArrayBuffer>;
	width: number;
	height: number;
}

type Detector = { detect(source: ImageBitmapSource): Promise<{ rawValue: string }[]> };

let detector: Detector | null | undefined;

async function nativeDetector(): Promise<Detector | null> {
	if (detector !== undefined) return detector;
	const BD = (globalThis as { BarcodeDetector?: { new (o: object): Detector; getSupportedFormats?(): Promise<string[]> } })
		.BarcodeDetector;
	detector = null;
	if (BD) {
		try {
			const formats = (await BD.getSupportedFormats?.()) ?? ['qr_code'];
			if (formats.includes('qr_code')) detector = new BD({ formats: ['qr_code'] });
		} catch {
			detector = null;
		}
	}

	return detector;
}

/** Decodes a QR code in pixels; null when none is found. */
export async function decodePixels(px: Pixels): Promise<string | null> {
	const native = await nativeDetector();
	if (native && typeof ImageData !== 'undefined') {
		const found = await native.detect(new ImageData(px.data, px.width, px.height));
		if (found.length) return found[0].rawValue;
	}

	const { default: jsQR } = await import('jsqr');
	return jsQR(px.data, px.width, px.height, { inversionAttempts: 'attemptBoth' })?.data ?? null;
}

/** Decodes a photo of a QR code, trying a few sizes (receipt codes are dense). */
export async function decodeFile(file: Blob): Promise<string | null> {
	const bitmap = await createImageBitmap(file);
	try {
		for (const max of [1600, 1000, 2400]) {
			const scale = Math.min(1, max / Math.max(bitmap.width, bitmap.height));
			const w = Math.round(bitmap.width * scale);
			const h = Math.round(bitmap.height * scale);
			const canvas = new OffscreenCanvas(w, h);
			const ctx = canvas.getContext('2d', { willReadFrequently: true })!;
			ctx.drawImage(bitmap, 0, 0, w, h);
			const text = await decodePixels(ctx.getImageData(0, 0, w, h));
			if (text) return text;
		}

		return null;
	} finally {
		bitmap.close();
	}
}

/**
 * Scans the camera's picture into video until a code that accepts says
 * it wants is found (a receipt link by default); call the returned stop
 * function to end early. Rejects when the camera can't be opened.
 */
export async function scanCamera(
	video: HTMLVideoElement,
	onCode: (text: string) => void,
	accepts: (text: string) => boolean = (t) => receiptLink(t) !== null
): Promise<() => void> {
	const stream = await navigator.mediaDevices.getUserMedia({
		video: { facingMode: { ideal: 'environment' }, width: { ideal: 1920 }, height: { ideal: 1080 } },
		audio: false
	});

	video.srcObject = stream;
	video.setAttribute('playsinline', '');
	await video.play();

	let stopped = false;
	let timer: ReturnType<typeof setTimeout>;
	const stop = () => {
		stopped = true;
		clearTimeout(timer);
		stream.getTracks().forEach((t) => t.stop());
		video.srcObject = null;
	};

	const canvas = document.createElement('canvas');
	const ctx = canvas.getContext('2d', { willReadFrequently: true })!;

	const tick = async () => {
		if (stopped) return;
		if (video.videoWidth) {
			canvas.width = video.videoWidth;
			canvas.height = video.videoHeight;
			ctx.drawImage(video, 0, 0);
			const text = await decodePixels(ctx.getImageData(0, 0, canvas.width, canvas.height)).catch(() => null);
			if (text && accepts(text) && !stopped) {
				stop();
				onCode(text);
				return;
			}
		}

		timer = setTimeout(tick, 250);
	};

	tick();

	return stop;
}

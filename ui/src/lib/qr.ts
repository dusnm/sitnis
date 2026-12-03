// Reads receipt QR codes in the browser: from the camera or a photo.
// ZXing decodes in a worker (qr.worker.ts), off the page's thread; from the
// camera, the browser's own BarcodeDetector (Chrome on Android) is used
// instead when it has one. Camera frames are cropped to the guide's square
// and scaled down first: decoding a full 1080p frame is what made scanning
// slow.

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

// The decoding worker, started on first use; requests are matched to
// answers by id.
let worker: Worker | null = null;
let nextID = 0;
const pending = new Map<number, (text: string | null) => void>();

function decoder(): Worker {
	if (worker) return worker;
	worker = new Worker(new URL('./qr.worker.ts', import.meta.url), { type: 'module' });
	worker.onmessage = (e: MessageEvent<{ id: number; text: string | null; error?: string }>) => {
		if (e.data.error) console.warn('QR decoder:', e.data.error);
		pending.get(e.data.id)?.(e.data.text);
		pending.delete(e.data.id);
	};

	return worker;
}

/** Decodes a QR code in pixels; null when none is found. The pixels' buffer is handed to the decoder. */
export function decodePixels(px: Pixels): Promise<string | null> {
	const id = nextID++;
	return new Promise((resolve) => {
		pending.set(id, resolve);
		decoder().postMessage({ id, data: px.data.buffer, width: px.width, height: px.height }, [px.data.buffer]);
	});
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

/** The part of a video frame to decode, and the size to scale it to. */
export interface Rect {
	sx: number;
	sy: number;
	sw: number;
	sh: number;
	dw: number;
	dh: number;
}

/** The centre square, frac of the shorter side (the scan page's guide), at most max pixels wide. */
export function cropRect(w: number, h: number, frac = 0.7, max = 800): Rect {
	const side = Math.round(Math.min(w, h) * frac);
	const d = Math.min(side, max);

	return { sx: Math.round((w - side) / 2), sy: Math.round((h - side) / 2), sw: side, sh: side, dw: d, dh: d };
}

/** The whole frame, at most max pixels wide. */
export function fullRect(w: number, h: number, max = 1280): Rect {
	const scale = Math.min(1, max / w);

	return { sx: 0, sy: 0, sw: w, sh: h, dw: Math.round(w * scale), dh: Math.round(h * scale) };
}

/** Remembers texts for ms: seen(text) is true when it was seen in that time. */
export function recently(ms: number, now: () => number = () => Date.now()) {
	const last = new Map<string, number>();

	return (text: string): boolean => {
		const t = now();
		const before = last.get(text);
		last.set(text, t);

		return before !== undefined && t - before < ms;
	};
}

type Detector = { detect(source: ImageBitmapSource): Promise<{ rawValue: string }[]> };

let native: Promise<Detector | null> | undefined;

/** The browser's own QR reader (Chrome on Android); null where there is none. */
function nativeDetector(): Promise<Detector | null> {
	native ??= (async () => {
		const BD = (globalThis as { BarcodeDetector?: { new (o: object): Detector; getSupportedFormats?(): Promise<string[]> } })
			.BarcodeDetector;
		if (!BD) return null;
		try {
			const formats = (await BD.getSupportedFormats?.()) ?? ['qr_code'];
			return formats.includes('qr_code') ? new BD({ formats: ['qr_code'] }) : null;
		} catch {
			return null;
		}
	})();

	return native;
}

export interface ScanOptions {
	/** Which codes to report; receipt links by default. */
	accepts?: (text: string) => boolean;
	/**
	 * Keep scanning after a code (batch scanning): the same text is not
	 * reported again for 3 seconds. Otherwise the camera stops at the first.
	 */
	continuous?: boolean;
}

/** A running camera scan. */
export interface Scanner {
	stop(): void;
	/** Turns the flashlight on or off; absent where the camera has none. */
	torch?: (on: boolean) => Promise<void>;
	/** Zooms the camera (1 = none, up to maxZoom); absent where it can't. */
	zoom?: (level: number) => Promise<void>;
	maxZoom: number;
}

// Camera capabilities the DOM types don't list yet (Chrome on Android).
interface CameraCaps {
	torch?: boolean;
	zoom?: { min: number; max: number };
	focusMode?: string[];
}

/**
 * Scans the camera's picture into video and reports codes accepts wants
 * to onCode. Rejects when the camera can't be opened.
 */
export async function scanCamera(video: HTMLVideoElement, onCode: (text: string) => void, opts: ScanOptions = {}): Promise<Scanner> {
	const accepts = opts.accepts ?? ((t: string) => receiptLink(t) !== null);
	const stream = await navigator.mediaDevices.getUserMedia({
		video: { facingMode: { ideal: 'environment' }, width: { ideal: 1920 }, height: { ideal: 1080 } },
		audio: false
	});

	video.srcObject = stream;
	video.setAttribute('playsinline', '');
	await video.play();

	const track = stream.getVideoTracks()[0];
	const caps = (track?.getCapabilities?.() ?? {}) as CameraCaps;
	const constrain = (c: object) => track.applyConstraints({ advanced: [c as MediaTrackConstraintSet] });
	if (caps.focusMode?.includes('continuous')) await constrain({ focusMode: 'continuous' }).catch(() => {});

	let stopped = false;
	const stop = () => {
		stopped = true;
		stream.getTracks().forEach((t) => t.stop());
		video.srcObject = null;
	};

	const detector = await nativeDetector();
	const canvas = document.createElement('canvas');
	const ctx = canvas.getContext('2d', { willReadFrequently: true })!;
	const seen = recently(3000);
	let attempt = 0;

	// One frame: the browser's reader gets the video as is; ZXing gets the
	// guide's square, and every fourth time the whole frame, so a code
	// outside the guide is still found.
	const read = async (): Promise<string | null> => {
		if (!video.videoWidth) return null;
		if (detector) {
			const found = await detector.detect(video).catch(() => []);
			return found[0]?.rawValue ?? null;
		}

		const r = attempt++ % 4 === 3 ? fullRect(video.videoWidth, video.videoHeight) : cropRect(video.videoWidth, video.videoHeight);
		canvas.width = r.dw;
		canvas.height = r.dh;
		ctx.drawImage(video, r.sx, r.sy, r.sw, r.sh, 0, 0, r.dw, r.dh);

		return decodePixels(ctx.getImageData(0, 0, r.dw, r.dh)).catch(() => null);
	};

	// The next attempt starts when the last one ends, on the next video
	// frame; a timer as well, for when the browser draws no frames (a
	// hidden or background view), so scanning never stalls.
	const next = () => {
		if (stopped) return;
		let started = false;
		const go = () => {
			if (started) return;
			started = true;
			void tick();
		};

		if ('requestVideoFrameCallback' in video) video.requestVideoFrameCallback(go);
		else requestAnimationFrame(go);
		setTimeout(go, 100);
	};

	const tick = async () => {
		if (stopped) return;
		const text = await read();
		if (text && !stopped && accepts(text) && !seen(text)) {
			if (!opts.continuous) {
				stop();
				onCode(text);
				return;
			}

			onCode(text);
		}

		next();
	};

	next();

	return {
		stop,
		torch: caps.torch ? (on) => constrain({ torch: on }) : undefined,
		zoom: caps.zoom && caps.zoom.max > 1 ? (level) => constrain({ zoom: Math.min(Math.max(level, caps.zoom!.min), caps.zoom!.max) }) : undefined,
		maxZoom: caps.zoom?.max ?? 1
	};
}

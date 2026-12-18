<script lang="ts">
	import Camera from '@lucide/svelte/icons/camera';
	import Check from '@lucide/svelte/icons/check';
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import Copy from '@lucide/svelte/icons/copy';
	import Flashlight from '@lucide/svelte/icons/flashlight';
	import { goto } from '$app/navigation';
	import { onDestroy, onMount } from 'svelte';
	import { ApiError, post } from '#lib/api.ts';
	import { setDraft } from '#lib/draft.svelte.ts';
	import { loadCategories } from '#lib/categories.svelte.ts';
	import MemberSelect from '#lib/components/MemberSelect.svelte';
	import ReceiptVerifyGuide from '#lib/components/ReceiptVerifyGuide.svelte';
	import { shared } from '#lib/members.ts';
	import { session } from '#lib/session.svelte.ts';
	import { parseIps, suggestCode } from '#lib/ips.ts';
	import { money } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import { decodeFile, receiptLink, scanCamera, type Scanner } from '#lib/qr.ts';
	import type { Expense } from '#lib/types.ts';

	type Mode = 'camera' | 'photo' | 'link';

	let mode = $state<Mode>('camera');
	let video = $state<HTMLVideoElement>();
	let scanner = $state<Scanner | null>(null);
	let cameraOn = $state(false);
	let torchOn = $state(false);
	let zoomed = $state(false);
	// A green flash on the viewfinder when a receipt is read.
	let hit = $state(false);

	// The receipts scanned since the camera was opened: the camera keeps
	// scanning, each is imported in the background and listed here.
	interface Scanned {
		link: string;
		status: 'loading' | 'done' | 'exists' | 'error';
		expense?: Expense;
		error?: string;
	}

	let batch = $state<Scanned[]>([]);
	let busy = $state(false);
	let error = $state('');
	let pasted = $state('');
	let existing = $state<string | null>(null);

	const cameraSupported = typeof navigator !== 'undefined' && !!navigator.mediaDevices?.getUserMedia;

	// Whose the scanned receipts are: yours unless you pick another
	// member; it holds while the page is open.
	let ownerID = $state('');

	async function startCamera() {
		error = '';
		existing = null;
		if (!video) return;
		try {
			scanner = await scanCamera(video, onCameraCode, {
				accepts: (text) => receiptLink(text) !== null || parseIps(text) !== null,
				continuous: true
			});
			cameraOn = true;
		} catch (err) {
			cameraOn = false;
			error =
				err instanceof DOMException && err.name === 'NotAllowedError'
					? 'Pristup kameri nije dozvoljen. Dozvolite ga u podešavanjima pregledača ili otpremite fotografiju.'
					: 'Kamera nije dostupna. Otpremite fotografiju računa ili nalepite link.';
		}
	}

	function stopCamera() {
		scanner?.stop();
		scanner = null;
		cameraOn = false;
		torchOn = false;
		zoomed = false;
	}

	// The camera opens by itself when the browser says it may already;
	// otherwise the button asks, so no permission prompt comes unasked.
	onMount(async () => {
		if (!cameraSupported || mode !== 'camera') return;
		try {
			const p = await navigator.permissions.query({ name: 'camera' as PermissionName });
			if (p.state === 'granted' && mode === 'camera' && !cameraOn) await startCamera();
		} catch {
			// The browser can't tell (Firefox): the button it is.
		}
	});

	// From the camera: a receipt joins the batch and the camera keeps going;
	// an IPS payment code needs checking in the form, so the camera stops.
	function onCameraCode(text: string) {
		const link = receiptLink(text);
		if (!link) {
			stopCamera();
			handleCode(text);
			return;
		}

		if (batch.some((b) => b.link === link)) return;
		hit = true;
		setTimeout(() => (hit = false), 400);
		navigator.vibrate?.(60);
		const entry: Scanned = { link, status: 'loading' };
		batch.unshift(entry);
		importInBatch(batch[0]);
	}

	async function importInBatch(entry: Scanned) {
		try {
			const { data } = await post<Expense>('/receipts', { url: entry.link, owner_id: ownerID || undefined });
			entry.expense = data;
			entry.status = 'done';
		} catch (err) {
			if (err instanceof ApiError && err.status === 409) {
				entry.status = 'exists';
			} else {
				entry.status = 'error';
				entry.error = message(err, 'receipt');
			}
		}
	}

	async function toggleTorch() {
		if (!scanner?.torch) return;
		await scanner.torch(!torchOn).catch(() => {});
		torchOn = !torchOn;
	}

	async function toggleZoom() {
		if (!scanner?.zoom) return;
		await scanner.zoom(zoomed ? 1 : Math.min(2, scanner.maxZoom)).catch(() => {});
		zoomed = !zoomed;
	}

	function select(m: Mode) {
		if (m !== 'camera') stopCamera();
		mode = m;
		error = '';
		existing = null;
	}

	onDestroy(stopCamera);

	async function onFile(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (file) await readImage(file);
	}

	// Ctrl/⌘+V anywhere on the page with an image on the clipboard (a
	// screenshot, a copied photo) reads it like an uploaded photo. Text
	// pastes are left alone, so the link field works as before.
	async function onClipboard(e: ClipboardEvent) {
		const file = [...(e.clipboardData?.items ?? [])].find((i) => i.kind === 'file' && i.type.startsWith('image/'))?.getAsFile();
		if (!file || busy) return;
		e.preventDefault();
		stopCamera();
		await readImage(file);
	}

	async function readImage(file: Blob) {
		error = '';
		existing = null;
		busy = true;
		try {
			const text = await decodeFile(file);
			if (!text) {
				error = 'QR kod nije pronađen na slici. Probajte oštriju fotografiju na kojoj je kod ceo i ravno snimljen.';
				return;
			}

			await handleCode(text);
		} catch {
			error = 'Slika ne može da se pročita.';
		} finally {
			busy = false;
		}
	}

	async function onPaste(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		existing = null;
		await handleCode(pasted);
	}

	// A fiscal receipt is imported; an IPS payment code (bills, payment
	// slips) opens the new expense form, prefilled, to check and save.
	async function handleCode(text: string) {
		const link = receiptLink(text.trim());
		if (link) return importLink(link);

		const ips = parseIps(text);
		if (!ips) {
			error =
				'QR kod nije ni sa fiskalnog računa (link na suf.purs.gov.rs) ni NBS IPS kod za plaćanje (sa uplatnice ili računa).';
			return;
		}

		// The household's category for what the payee suggests (utilities,
		// phone and internet); none when it can't be told or loaded.
		const code = suggestCode(ips.merchant);
		const categoryID = code ? (await loadCategories().catch(() => [])).find((c) => c.code === code)?.id : undefined;

		setDraft({
			id: '',
			owner_id: ownerID,
			issued_at: new Date().toISOString(),
			total: ips.amount ?? 0,
			currency: ips.currency,
			merchant: ips.merchant,
			// NaN: no amount in the code; the form leaves it for the user.
			items: [{ id: '', name: ips.purpose, quantity_milli: 1000, total: ips.amount ?? NaN, category_id: categoryID }]
		});
		await goto('/expenses/new');
	}

	async function importLink(link: string) {
		busy = true;
		error = '';
		try {
			const { data } = await post<Expense>('/receipts', { url: link, owner_id: ownerID || undefined });
			await goto(`/expenses/${data.id}`);
		} catch (err) {
			error = message(err, 'receipt');
			// Already imported: offer the way to it when the API says where.
			if (err instanceof ApiError && err.status === 409) existing = link;
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Skeniraj račun · Sitniš</title></svelte:head>
<svelte:window onpaste={onClipboard} />

<h1>Skeniraj račun</h1>
<p class="muted lead">QR kod sa fiskalnog računa ili NBS IPS uplatnice.</p>

{#if shared(session.household)}
	<label class="for">
		<span>Za koga</span>
		<MemberSelect value={ownerID} onchange={(id) => (ownerID = id === session.userID ? '' : id)} />
	</label>
{/if}

<div class="tabs" role="tablist">
	<button role="tab" aria-selected={mode === 'camera'} class:on={mode === 'camera'} onclick={() => select('camera')}>Kamera</button>
	<button role="tab" aria-selected={mode === 'photo'} class:on={mode === 'photo'} onclick={() => select('photo')}>Fotografija</button>
	<button role="tab" aria-selected={mode === 'link'} class:on={mode === 'link'} onclick={() => select('link')}>Link</button>
</div>

{#if error}
	<div class="alert" role="alert">
		{error}
		{#if existing}<a href="/expenses">Pogledajte troškove</a>.{/if}
	</div>
{/if}

{#if busy}
	<div class="notice"><span class="spinner"></span> Uvozim račun…</div>
{/if}

<div class="card">
	{#if mode === 'camera'}
		<div class="stack">
			<div class="viewfinder" class:live={cameraOn} class:hit>
				<!-- svelte-ignore a11y_media_has_caption -->
				<video bind:this={video} muted playsinline></video>
				{#if cameraOn}
					<div class="frame" aria-hidden="true"></div>
				{:else if cameraSupported}
					<!-- The whole box turns the camera on. -->
					<button type="button" class="idle start" disabled={busy} onclick={startCamera}>
						<Camera size={44} strokeWidth={1.6} aria-hidden="true" />
						<span>Uključi kameru</span>
					</button>
				{:else}
					<div class="idle muted">Ovaj pregledač ne podržava kameru</div>
				{/if}
			</div>
			{#if cameraOn}
				<p class="small muted center">Usmerite kameru na QR kod; skeniranje je automatsko, račun za računom.</p>
				<div class="row controls">
					{#if scanner?.torch}
						<button class="btn small" aria-pressed={torchOn} class:on={torchOn} onclick={toggleTorch}><Flashlight size={16} aria-hidden="true" /> Svetlo</button>
					{/if}
					{#if scanner?.zoom}
						<button class="btn small" aria-pressed={zoomed} class:on={zoomed} onclick={toggleZoom}>2× Uvećaj</button>
					{/if}
					<button class="btn small" onclick={stopCamera}>Isključi kameru</button>
				</div>
			{/if}
		</div>
	{:else if mode === 'photo'}
		<label class="drop">
			<input type="file" accept="image/*" onchange={onFile} disabled={busy} />
			<strong>Izaberite fotografiju računa ili uplatnice</strong>
			<span class="small muted">Na telefonu možete i odmah da slikate, a na računaru i da nalepite sliku (Ctrl+V ili ⌘V). QR kod treba da bude ceo i oštar.</span>
		</label>
	{:else}
		<form class="stack" onsubmit={onPaste}>
			<label class="field">
				<span>Link ili tekst iz QR koda</span>
				<!-- A textarea: an IPS code's payee spans lines (name, then address). -->
				<textarea
					bind:value={pasted}
					required
					rows="3"
					placeholder="https://suf.purs.gov.rs/v/?vl=… ili K:PR|V:01|…"
					autocomplete="off"
					spellcheck="false"
				></textarea>
			</label>
			<button class="btn primary" disabled={busy}>Uvezi</button>
		</form>
	{/if}
</div>

<ReceiptVerifyGuide />

<details class="how small muted">
	<summary>Kako radi?</summary>
	<p>
		Skenirajte QR kodove sa fiskalnih računa, jedan za drugim: kamera ostaje uključena, iznos i datum se upisuju odmah, a stavke
		stižu sa portala Poreske uprave. Može i NBS IPS QR kod sa uplatnice ili računa za plaćanje: podaci se popunjavaju u formular
		koji proverite i sačuvate.
	</p>
</details>

{#if batch.length}
	<section class="card stack batch" aria-live="polite">
		<div class="spread">
			<h2>U ovoj seriji: {batch.length}</h2>
			<a class="btn primary small" href="/expenses">Gotovo</a>
		</div>
		<ul class="list">
			{#each batch as b (b.link)}
				<li class="entry">
					{#if b.status === 'loading'}
						<span class="spinner"></span>
						<span class="what muted">Uvozim račun…</span>
					{:else if b.status === 'done' && b.expense}
						<span class="ok" aria-hidden="true"><Check size={18} /></span>
						<a class="what" href={`/expenses/${b.expense.id}`}>{b.expense.merchant || 'Račun'}</a>
						<span class="num">{money(b.expense.total, b.expense.currency)}</span>
					{:else if b.status === 'exists'}
						<span class="muted" aria-hidden="true"><Copy size={18} /></span>
						<span class="what muted">Već unet</span>
						<a class="small" href="/expenses">Troškovi</a>
					{:else}
						<span class="bad" aria-hidden="true"><CircleAlert size={18} /></span>
						<span class="what">{b.error}</span>
					{/if}
				</li>
			{/each}
		</ul>
	</section>
{/if}

<style>
	.for {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 12px;
		font-size: 0.9rem;
	}

	.tabs {
		display: flex;
		gap: 4px;
		padding: 4px;
		margin: 16px 0;
		background: var(--surface-2);
		border-radius: var(--radius);
	}

	.tabs button {
		flex: 1;
		padding: 8px;
		border: 0;
		border-radius: calc(var(--radius) - 2px);
		background: transparent;
		color: var(--muted);
		font: inherit;
		font-weight: 550;
		cursor: pointer;
	}

	.tabs button.on {
		background: var(--surface);
		color: var(--text);
		box-shadow: var(--shadow);
	}

	.lead {
		margin-top: -8px;
	}

	.how {
		margin-top: 12px;
	}

	.how summary {
		cursor: pointer;
		width: fit-content;
	}

	.how p {
		margin: 6px 0 0;
	}

	.viewfinder {
		position: relative;
		width: 100%;
		max-width: 480px;
		margin: 0 auto;
		aspect-ratio: 4 / 3;
		overflow: hidden;
		border-radius: var(--radius);
		background: #111;
		/* The guide's size follows the box (cq units). */
		container-type: size;
	}

	/* On phones the viewfinder takes the screen down to the tab bar, and is
	   at least as tall as it is wide. */
	@media (max-width: 720px) {
		.viewfinder {
			max-width: none;
			aspect-ratio: auto;
			height: max(calc(100dvh - 390px - env(safe-area-inset-bottom)), 300px);
		}
	}

	video {
		width: 100%;
		height: 100%;
		object-fit: cover;
		display: block;
	}

	.viewfinder:not(.live) video {
		visibility: hidden;
	}

	.idle {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		color: #bbb;
	}

	.start {
		place-content: center;
		gap: 10px;
		border: 0;
		background: none;
		font: inherit;
		font-weight: 600;
		font-size: 1.05rem;
		color: #eee;
		cursor: pointer;
	}

	.start :global(svg) {
		justify-self: center;
	}

	.start:hover,
	.start:focus-visible {
		background: rgb(255 255 255 / 6%);
	}

	/* The guide: the square the scanner reads first (qr.ts cropRect). */
	.frame {
		position: absolute;
		inset: 0;
		margin: auto;
		/* 70% of the box's shorter side: never more than the square the
		   scanner reads (70% of the video's shorter side, which covers the
		   box). */
		width: min(70cqw, 70cqh);
		height: min(70cqw, 70cqh);
		border: 3px solid rgba(255, 255, 255, 0.9);
		border-radius: 12px;
		box-shadow: 0 0 0 100vmax rgba(0, 0, 0, 0.35);
		transition: border-color 0.15s;
	}

	.hit .frame {
		border-color: #3ddc84;
	}

	.controls {
		justify-content: center;
		gap: 8px;
	}

	.controls .on {
		border-color: var(--accent);
		color: var(--accent);
	}

	.batch {
		margin-top: var(--space);
	}

	.batch h2 {
		margin: 0;
		font-size: 1.05rem;
	}

	.batch .list {
		margin: 0;
	}

	.entry {
		display: flex;
		align-items: center;
		gap: 10px;
		min-height: 40px;
	}

	.entry .what {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.ok {
		display: inline-flex;
		color: var(--accent);
	}

	.bad {
		display: inline-flex;
		color: var(--danger);
	}

	.drop {
		display: grid;
		gap: 6px;
		place-items: center;
		text-align: center;
		padding: 40px 16px;
		border: 2px dashed var(--border);
		border-radius: var(--radius);
		cursor: pointer;
	}

	.drop:hover {
		border-color: var(--accent);
	}

	.drop input {
		position: absolute;
		width: 1px;
		height: 1px;
		opacity: 0;
	}

	.drop:focus-within {
		outline: 2px solid var(--accent);
	}

	.center {
		text-align: center;
		/* margin-bottom only: the stack spaces it from what's above. */
		margin-bottom: 0;
	}
</style>

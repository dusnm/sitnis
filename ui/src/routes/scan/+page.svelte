<script lang="ts">
	import { goto } from '$app/navigation';
	import { onDestroy } from 'svelte';
	import { ApiError, post } from '#lib/api.ts';
	import { setDraft } from '#lib/draft.svelte.ts';
	import { loadCategories } from '#lib/categories.svelte.ts';
	import { parseIps, suggestCode } from '#lib/ips.ts';
	import { message } from '#lib/messages.ts';
	import { decodeFile, receiptLink, scanCamera } from '#lib/qr.ts';
	import type { Expense } from '#lib/types.ts';

	type Mode = 'camera' | 'photo' | 'link';

	let mode = $state<Mode>('camera');
	let video = $state<HTMLVideoElement>();
	let stop: (() => void) | null = null;
	let cameraOn = $state(false);
	let busy = $state(false);
	let error = $state('');
	let pasted = $state('');
	let existing = $state<string | null>(null);

	const cameraSupported = typeof navigator !== 'undefined' && !!navigator.mediaDevices?.getUserMedia;

	async function startCamera() {
		error = '';
		existing = null;
		if (!video) return;
		try {
			stop = await scanCamera(
				video,
				(text) => {
					cameraOn = false;
					stop = null;
					handleCode(text);
				},
				(text) => receiptLink(text) !== null || parseIps(text) !== null
			);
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
		stop?.();
		stop = null;
		cameraOn = false;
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
			owner_id: '',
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
			const { data } = await post<Expense>('/receipts', { url: link });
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
<p class="muted">
	Skenirajte QR kod sa fiskalnog računa: iznos i datum se upisuju odmah, a stavke stižu sa portala Poreske uprave. Može i NBS
	IPS QR kod sa uplatnice ili računa za plaćanje: podaci se popunjavaju u formular koji proverite i sačuvate.
</p>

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
			<div class="viewfinder" class:live={cameraOn}>
				<!-- svelte-ignore a11y_media_has_caption -->
				<video bind:this={video} muted playsinline></video>
				{#if cameraOn}
					<div class="frame" aria-hidden="true"></div>
				{:else}
					<div class="idle muted">
						{cameraSupported ? 'Kamera je isključena' : 'Ovaj pregledač ne podržava kameru'}
					</div>
				{/if}
			</div>
			{#if cameraOn}
				<p class="small muted center">Usmerite kameru na QR kod; skeniranje je automatsko.</p>
				<button class="btn center-btn" onclick={stopCamera}>Isključi kameru</button>
			{:else}
				<button class="btn primary center-btn" disabled={!cameraSupported || busy} onclick={startCamera}>Uključi kameru</button>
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

<style>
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

	.viewfinder {
		position: relative;
		width: 100%;
		max-width: 480px;
		margin: 0 auto;
		aspect-ratio: 4 / 3;
		overflow: hidden;
		border-radius: var(--radius);
		background: #111;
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

	.frame {
		position: absolute;
		inset: 15% 25%;
		border: 3px solid rgba(255, 255, 255, 0.9);
		border-radius: 12px;
		box-shadow: 0 0 0 100vmax rgba(0, 0, 0, 0.35);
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

	.center-btn {
		display: flex;
		width: fit-content;
		margin-inline: auto;
	}

	.center {
		text-align: center;
		/* margin-bottom only: the stack spaces it from what's above. */
		margin-bottom: 0;
	}
</style>

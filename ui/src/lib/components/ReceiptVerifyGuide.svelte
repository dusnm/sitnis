<script lang="ts">
	// For a receipt whose QR code can't be read: find it on the Tax
	// Administration's portal by the four values printed on it, then bring
	// the QR code the portal shows back as a screenshot. The portal's form
	// is behind reCAPTCHA, so the user fills it in there.
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import ExternalLink from '@lucide/svelte/icons/external-link';
	import ScanQrCode from '@lucide/svelte/icons/scan-qr-code';
	import { exampleReceipt, verifyFields, verifyURL } from '#lib/verifyGuide.ts';

	// A field's number goes on its first line only: the PFR number wraps.
	const first = (i: number) => {
		const line = exampleReceipt[i];
		const prev = exampleReceipt[i - 1];
		return 'field' in line && !(prev && 'field' in prev && prev.field === line.field);
	};
</script>

<details class="guide">
	<summary>
		<ScanQrCode size={18} aria-hidden="true" />
		<span>Račun ne može da se skenira?</span>
		<ChevronRight class="chevron" size={16} aria-hidden="true" />
	</summary>
	<div class="card body">
		<p class="intro muted">
			Ako je QR kod izbledeo, pocepan ili zgužvan, račun možete da pronađete na portalu Poreske uprave po podacima sa njegovog dna.
		</p>

		<ol class="steps first">
			<li>
				<strong>Otvorite proveru računa na portalu</strong>
				<a class="btn primary small" href={verifyURL} target="_blank" rel="noopener noreferrer">
					Provera računa <ExternalLink size={14} aria-hidden="true" />
				</a>
			</li>
			<li>
				<strong>Prepišite četiri podatka sa računa</strong>
				<ol class="fields">
					{#each verifyFields as f, i (f.label)}
						<li>
							<span class="step" aria-hidden="true">{i + 1}</span>
							<span><b>{f.label}</b><br /><span class="muted">{f.hint}</span></span>
						</li>
					{/each}
				</ol>
			</li>
		</ol>

		<figure>
			<div class="receipt" role="img" aria-label="Primer fiskalnog računa sa označenim podacima za proveru">
				{#each exampleReceipt as line, i (i)}
					{#if 'qr' in line}
						<div class="qr" aria-hidden="true">QR kod</div>
					{:else if line.field}
						<div class="line mark" aria-hidden="true">{#if first(i)}<span class="step">{line.field}</span>{/if}{line.text}</div>
					{:else}
						<div class="line" aria-hidden="true">{line.text || ' '}</div>
					{/if}
				{/each}
			</div>
			<figcaption class="small muted">Primer računa: prodavnica i brojevi su izmišljeni.</figcaption>
		</figure>

		<ol class="steps last" start="3">
			<li>
				<strong>Pošaljite formular</strong>
				<span class="muted">Portal proverava da ga popunjava osoba, pa to morate da uradite vi: Sitniš ne može da ga pošalje umesto vas.</span>
			</li>
			<li>
				<strong>Vratite račun ovde</strong>
				<span class="muted">
					Portal prikazuje račun sa QR kodom. Napravite snimak ekrana i nalepite ga na ovoj strani (Ctrl+V ili ⌘V), a na telefonu ga
					izaberite pod „Fotografija“.
				</span>
			</li>
		</ol>
	</div>
</details>

<style>
	.guide {
		margin-top: 8px;
	}

	.guide summary {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		padding: 8px 12px;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
		color: var(--accent);
		font-weight: 600;
		cursor: pointer;
		list-style: none;
	}

	.guide summary::-webkit-details-marker {
		display: none;
	}

	.guide summary:hover {
		background: var(--accent-soft);
	}

	.guide summary :global(.chevron) {
		transition: rotate 0.15s;
	}

	.guide[open] summary :global(.chevron) {
		rotate: 90deg;
	}

	.body {
		display: grid;
		grid-template-columns: 1fr;
		grid-template-areas: 'intro' 'first' 'receipt' 'last';
		gap: 16px;
		margin-top: 10px;
		font-size: 0.9rem;
	}

	/* Wide: the steps on the left, the receipt beside them. */
	@media (min-width: 760px) {
		.body {
			grid-template-columns: minmax(0, 1fr) auto;
			grid-template-areas: 'intro receipt' 'first receipt' 'last receipt';
			grid-template-rows: auto auto 1fr;
			column-gap: 28px;
		}
	}

	.intro {
		grid-area: intro;
		margin: 0;
	}

	.first {
		grid-area: first;
	}

	.last {
		grid-area: last;
	}

	.steps {
		display: grid;
		gap: 16px;
		margin: 0;
		padding: 0;
		list-style: none;
		counter-reset: step;
	}

	.steps.last {
		counter-reset: step 2;
		align-content: start;
	}

	.steps > li {
		position: relative;
		display: grid;
		gap: 6px;
		justify-items: start;
		padding-left: 2.4em;
		counter-increment: step;
	}

	/* The steps' numbers: plain, so they aren't mistaken for the fields'. */
	.steps > li::before {
		content: counter(step) '.';
		position: absolute;
		left: 0;
		top: 0;
		color: var(--muted);
		font-weight: 650;
		font-variant-numeric: tabular-nums;
	}

	.fields {
		display: grid;
		gap: 8px;
		margin: 2px 0 0;
		padding: 0;
		list-style: none;
	}

	.fields li {
		display: flex;
		align-items: flex-start;
		gap: 10px;
	}

	.fields .step {
		flex: none;
		margin: 1px 0 0;
	}

	.step {
		/* A line box as tall as the circle centres the digit on its baseline. */
		display: inline-block;
		width: 18px;
		height: 18px;
		margin-right: 6px;
		border-radius: 50%;
		background: var(--accent);
		color: var(--on-accent);
		font: 650 11px/18px system-ui, sans-serif;
		font-variant-numeric: tabular-nums;
		text-align: center;
		vertical-align: middle;
		white-space: nowrap;
	}

	figure {
		grid-area: receipt;
		margin: 0;
		display: grid;
		gap: 6px;
		justify-items: center;
		align-content: start;
	}

	.receipt {
		/* Thermal paper: always light, whatever the theme. */
		width: fit-content;
		max-width: 100%;
		overflow-x: auto;
		padding: 14px 16px 14px 2.6em;
		background: #fdfdfb;
		color: #222;
		border-radius: 4px;
		box-shadow: var(--shadow);
		font-family: ui-monospace, 'SFMono-Regular', Menlo, Consolas, monospace;
		font-size: 0.72rem;
		line-height: 1.35;
	}

	.line {
		position: relative;
		white-space: pre;
	}

	.mark {
		background: color-mix(in srgb, var(--accent) 22%, transparent);
		border-radius: 2px;
	}

	.mark .step {
		position: absolute;
		left: -1.9em;
		top: 50%;
		translate: 0 -50%;
		margin: 0;
	}

	.qr {
		display: grid;
		place-items: center;
		width: 9em;
		aspect-ratio: 1;
		margin: 6px auto;
		border: 1px dashed #999;
		color: #777;
		font-family: system-ui, sans-serif;
	}
</style>

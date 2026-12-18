<script lang="ts">
	// For a receipt whose QR code can't be read: find it on the Tax
	// Administration's portal by the four values printed on it, then bring
	// the QR code the portal shows back as a screenshot. The portal's form
	// is behind reCAPTCHA, so the user fills it in there.
	import ExternalLink from '@lucide/svelte/icons/external-link';
	import { exampleReceipt, verifyFields, verifyURL } from '#lib/verifyGuide.ts';

	// A field's number goes on its first line only: the PFR number wraps.
	const first = (i: number) => {
		const line = exampleReceipt[i];
		const prev = exampleReceipt[i - 1];
		return 'field' in line && !(prev && 'field' in prev && prev.field === line.field);
	};
</script>

<details class="guide small">
	<summary>Račun ne može da se skenira?</summary>
	<div class="body">
		<p class="muted">
			Ako je QR kod izbledeo, pocepan ili zgužvan, račun možete da pronađete na portalu Poreske uprave po podacima sa njegovog dna.
		</p>
		<ol class="steps">
			<li>
				Otvorite proveru računa na portalu:
				<a class="btn small" href={verifyURL} target="_blank" rel="noopener noreferrer">
					Provera računa <ExternalLink size={14} aria-hidden="true" />
				</a>
			</li>
			<li>
				Prepišite četiri podatka sa računa (označeni su na primeru ispod):
				<ol class="fields">
					{#each verifyFields as f, i (f.label)}
						<li><span class="badge" aria-hidden="true">{i + 1}</span><strong>{f.label}</strong> <span class="muted">— {f.hint}</span></li>
					{/each}
				</ol>
			</li>
			<li>
				Pošaljite formular. Portal proverava da ga popunjava osoba, pa to morate da uradite vi: Sitniš ne može da ga pošalje umesto
				vas.
			</li>
			<li>
				Portal prikazuje račun sa QR kodom. Napravite snimak ekrana i nalepite ga ovde (Ctrl+V ili ⌘V), a na telefonu ga izaberite
				pod „Fotografija“.
			</li>
		</ol>

		<figure>
			<div class="receipt" role="img" aria-label="Primer fiskalnog računa sa označenim podacima za proveru">
				{#each exampleReceipt as line, i (i)}
					{#if 'qr' in line}
						<div class="qr" aria-hidden="true">QR kod</div>
					{:else if line.field}
						<div class="line mark" aria-hidden="true">{#if first(i)}<span class="badge">{line.field}</span>{/if}{line.text}</div>
					{:else}
						<div class="line" aria-hidden="true">{line.text || ' '}</div>
					{/if}
				{/each}
			</div>
			<figcaption class="muted">Primer računa: prodavnica i brojevi su izmišljeni.</figcaption>
		</figure>
	</div>
</details>

<style>
	.guide {
		margin-top: 8px;
	}

	.guide summary {
		cursor: pointer;
		width: fit-content;
		color: var(--muted);
	}

	.body {
		display: grid;
		gap: 12px;
		margin-top: 8px;
	}

	.body p {
		margin: 0;
	}

	.steps {
		display: grid;
		gap: 10px;
		margin: 0;
		padding-left: 1.4em;
	}

	.steps .btn {
		margin-left: 4px;
		vertical-align: middle;
	}

	.fields {
		display: grid;
		gap: 4px;
		margin: 6px 0 0;
		padding: 0;
		list-style: none;
	}

	.badge {
		display: inline-grid;
		place-items: center;
		width: 1.4em;
		height: 1.4em;
		margin-right: 6px;
		border-radius: 50%;
		background: var(--accent);
		color: var(--on-accent);
		font-size: 0.75rem;
		font-weight: 650;
		font-family: system-ui, sans-serif;
		line-height: 1;
	}

	figure {
		margin: 0;
		display: grid;
		gap: 6px;
		justify-items: center;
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

	.mark .badge {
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

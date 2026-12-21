<script lang="ts">
	// A fiscal receipt's copy for printing, e.g. as proof of purchase for a
	// warranty claim: its journal as the till printed it, in a till's
	// 80 mm column, with the QR code holding its verification link where
	// a till prints it. Moved to the end of <body>: while it prints
	// (html.printing-receipt), it's the only thing on the page.
	import { splitJournal } from '#lib/receiptPrint.ts';

	let { journal, qr }: { journal: string; qr: string } = $props();

	const parts = $derived(splitJournal(journal));

	function toBody(node: HTMLElement) {
		document.body.append(node);
		return { destroy: () => node.remove() };
	}
</script>

<div class="receipt-sheet" use:toBody aria-hidden="true">
	<div class="paper">
		<pre>{parts.before}</pre>
		<!-- The QR code's SVG, drawn here by the qrcode library from the link. -->
		<div class="qr">{@html qr}</div>
		{#if parts.after}<pre>{parts.after}</pre>{/if}
	</div>
</div>

<style>
	.receipt-sheet {
		display: none;
	}

	/* As the saved PDF lays it out: on A4, at its real size, 8 mm (about
	   30 px) from the top left corner; a long receipt goes on over the
	   next pages, from the same corner, each piece outlined, the QR code
	   never split. A page of its own name, so other printing keeps the
	   browser's defaults. */
	@media print {
		@page receipt {
			size: A4;
			margin: 8mm;
		}

		.receipt-sheet {
			page: receipt;
		}

		:global(html.printing-receipt body > :not(.receipt-sheet)) {
			display: none !important;
		}

		:global(html.printing-receipt) .receipt-sheet {
			display: block;
		}

		:global(html.printing-receipt),
		:global(html.printing-receipt body) {
			background: #fff !important;
		}
	}

	/* A till roll: 80 mm wide, 40 columns of IBM Plex Mono (0.6 em each)
	   in the 72 mm between its margins, black on white, outlined in a
	   thin black line where the roll's edges are. */
	.paper {
		width: 72mm;
		margin: 0;
		-webkit-box-decoration-break: clone;
		box-decoration-break: clone;
		padding: 4mm;
		box-sizing: content-box;
		border: 0.25mm solid #000;
		background: #fff;
		color: #000;
		font-family: 'IBM Plex Mono', ui-monospace, monospace;
		font-size: 3mm;
		line-height: 1.3;
		-webkit-print-color-adjust: exact;
		print-color-adjust: exact;
	}

	pre {
		margin: 0;
		font: inherit;
		white-space: pre;
	}

	/* As wide as the column: the link is long, so the code is dense. The
	   paper's 4 mm padding and the 4 mm above and below are its quiet zone. */
	.qr {
		width: 100%;
		margin: 4mm 0;
		break-inside: avoid;
	}

	.qr :global(svg) {
		display: block;
		width: 100%;
		height: auto;
	}
</style>

<script lang="ts">
	// Izveštaji is now Datoteke (/files); old links and bookmarks land there.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';

	$effect(() => {
		goto(`/files${page.url.search}${page.url.hash}`, { replaceState: true });
	});
</script>

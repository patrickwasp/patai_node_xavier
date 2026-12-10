<script lang="ts">
	import Search from "@lucide/svelte/icons/search"

	let { query = $bindable("") }: { query: string } = $props()
	const id = $props.id()
</script>

<label
	for={id}
	class="flex h-10 items-center gap-2 rounded-lg border bg-card px-3 text-muted-foreground focus-within:ring-2 focus-within:ring-ring"
>
	<Search aria-hidden="true" class="size-4 shrink-0" />
	<input
		{id}
		type="search"
		bind:value={query}
		placeholder="Find a setting"
		aria-label="Find a setting"
		autocomplete="off"
		class="h-full w-full min-w-0 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
	/>
</label>

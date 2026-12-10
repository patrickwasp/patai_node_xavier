<!-- When a day turns, in the node's time zone, and for an owner where to change it. -->
<script lang="ts">
	let { zone, change = false }: { zone: string; change?: boolean } = $props()
</script>

<p class="px-1 text-xs text-muted-foreground">
	Days turn at midnight, {zone}.{#if change}{" "}<a href="/system/#clock" class="underline underline-offset-4 hover:text-foreground"
			>Change</a
		>{/if}
</p>

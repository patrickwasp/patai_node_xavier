<script lang="ts">
	let { percent, label }: { percent: number; label: string } = $props()
	const value = $derived(Math.min(100, Math.max(0, percent)))
</script>

<div
	role="progressbar"
	aria-label={label}
	aria-valuemin={0}
	aria-valuemax={100}
	aria-valuenow={value}
	class="h-2 overflow-hidden rounded-full bg-muted"
>
	<div class="h-full rounded-full bg-primary" style="width: {value}%"></div>
</div>

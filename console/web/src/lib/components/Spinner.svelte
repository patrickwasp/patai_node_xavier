<script lang="ts">
	import LoaderCircle from "@lucide/svelte/icons/loader-circle"
	import { cn } from "#lib/utils.ts"

	let { class: className = "" }: { class?: string } = $props()
</script>

<LoaderCircle aria-hidden="true" class={cn("size-5 animate-spin motion-reduce:animate-none", className)} />

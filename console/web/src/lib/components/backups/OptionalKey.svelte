<!-- The backup key, only if the owner wants a check to open the backup too. -->
<script lang="ts">
	import { Button } from "#lib/components/ui/button/index.ts"
	import KeyInput from "./KeyInput.svelte"

	let using = $state(false)
</script>

{#if using}
	<KeyInput />
{:else}
	<Button type="button" size="sm" variant="ghost" class="justify-self-start" onclick={() => (using = true)}>
		Use the key too
	</Button>
{/if}

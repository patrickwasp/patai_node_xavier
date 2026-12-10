<!-- The password an action that can't be undone, or that hands out a way in, asks for, typed for it. -->
<script lang="ts">
	import Field from "./Field.svelte"
</script>

<Field
	label="Your password"
	name="current_password"
	type="password"
	autocomplete="current-password"
	hint="To confirm it's you."
	required
/>

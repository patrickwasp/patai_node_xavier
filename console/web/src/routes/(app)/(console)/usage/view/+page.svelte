<!-- One app's, who's or model's use: /usage/view/?app=<app>, ?who=<who> or ?model=<model>. -->
<script lang="ts">
	import UsageDetail from "#lib/components/usage/UsageDetail.svelte"
	import { session } from "#lib/state/node.svelte.ts"
</script>

<UsageDetail me={session().data?.id ?? ""} />

<!-- Remote access with Tailscale (docs/console.md): the owner's own Tailscale network, off until they turn it on. Each
     step shows only while it's missing, and the certificate is used as soon as their network can give one. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import { box } from "#lib/components/list/box.ts"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import TailscaleLoginLink from "#lib/components/system/TailscaleLoginLink.svelte"
	import TailscaleRunning from "#lib/components/system/TailscaleRunning.svelte"
	import TailscaleSettings from "#lib/components/system/TailscaleSettings.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import Switch from "#lib/components/ui/Switch.svelte"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { every, field } from "#lib/state/work.svelte.ts"
	import { tailscaleState } from "#lib/system.ts"
	import type { TailscaleStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	const ADMIN_MACHINES = "https://login.tailscale.com/admin/machines"

	const r = resource<TailscaleStatus>("/api/v1/tailscale")
	const status = $derived(r.data)
	let dialog = $state<"on" | "login" | "settings" | "logout" | "off" | null>(null)
	const only = (what: typeof dialog) => (open: boolean) => (dialog = open ? what : null)

	const running = $derived(status?.on === true && status.state === "Running")
	const starting = $derived(status?.on === true && ["starting", "Starting", "NoState"].includes(status.state))
	// Tailscale has no event: while it waits on something, the page looks again by itself. Waiting for HTTPS is the
	// owner's step in Tailscale's admin console, so the page goes on by itself once it's done.
	const waiting = $derived(starting || (status?.on === true && ["NeedsLogin", "NeedsMachineAuth"].includes(status.state)))
	const waitingForCertificate = $derived(running && !!status?.certificate.on && !status.certificate.in_use)
	$effect(() => {
		if (waiting) return every(() => r.refresh(), 3_000)
		if (waitingForCertificate) return every(() => r.refresh(), 5_000)
	})

	async function send(path: string, form: FormData, extra: Record<string, unknown> = {}) {
		r.set(
			await api<TailscaleStatus>(path, {
				method: path.endsWith("settings") ? "PUT" : "POST",
				body: { ...(form.has("current_password") ? { current_password: field(form, "current_password") } : {}), ...extra },
				timeoutMs: 90_000,
			}),
		)
		dialog = null
	}

	// The page itself may be on their Tailscale network, and would lose the node.
	const throughIt = $derived(
		!!status &&
			(window.location.hostname === status.name ||
				status.addresses.some((address) => window.location.hostname.replace(/^\[|\]$/g, "") === address)),
	)
	const losesPage = $derived(throughIt ? " You're reaching this page through Tailscale, so it will lose the node." : "")
</script>

<PageHead title="Remote access" />
<ErrorNote error={r.error} />
{#if status}
	<List>
		<ListRow name="Tailscale" sub={tailscaleState(status)}>
			{#snippet end()}
				{#if status.available}
					<Switch checked={status.on} label="Tailscale" onchange={(on) => (dialog = on ? "on" : "off")} />
				{/if}
			{/snippet}
		</ListRow>
	</List>
	{#if running}
		<TailscaleRunning {status} />
		<List>
			<ListRow name="Settings" onclick={() => (dialog = "settings")} />
			<ListRow name="Sign out" onclick={() => (dialog = "logout")} />
		</List>
	{:else if status.on && status.state === "NeedsMachineAuth"}
		<Notice level="warn" title="Approve this node in Tailscale">
			<a href={ADMIN_MACHINES} target="_blank" rel="noreferrer" class="underline underline-offset-4">Open Tailscale's admin console</a>
		</Notice>
	{:else if status.on && !starting}
		{#if status.login_url}
			<div class={cn(box, "p-4")}><TailscaleLoginLink url={status.login_url} onagain={() => (dialog = "login")} /></div>
		{:else}
			<div><Button size="lg" onclick={() => (dialog = "login")}>Sign in</Button></div>
		{/if}
	{/if}
{/if}

<FormDialog
	bind:open={() => dialog === "on", only("on")}
	title="Turn on Tailscale?"
	description="The node joins your Tailscale network once you sign in. Tailscale sees its name and when it's online, never what's said in Chat."
	submit="Turn on"
	action={(form) => send("/api/v1/tailscale/on", form)}
>
	<CurrentPassword />
</FormDialog>
<FormDialog
	bind:open={() => dialog === "login", only("login")}
	title="Sign in to Tailscale"
	description="Without an auth key, the node shows a link to sign in with."
	submit="Sign in"
	action={(form) =>
		send("/api/v1/tailscale/login", form, { auth_key: field(form, "auth_key"), control_url: field(form, "control_url") })}
>
	<Field label="Auth key" name="auth_key" autocomplete="off" hint="Optional. From Tailscale's admin console. Used once, not kept." />
	<Field
		label="Control server"
		name="control_url"
		placeholder="https://headscale.example.com"
		hint="Optional. Your own, such as Headscale's."
	/>
	<CurrentPassword />
</FormDialog>
{#if status && dialog === "settings"}
	<TailscaleSettings
		{status}
		onclose={() => (dialog = null)}
		save={(form, extra) => send("/api/v1/tailscale/settings", form, extra)}
	/>
{/if}
<FormDialog
	bind:open={() => dialog === "logout", only("logout")}
	title="Sign out of Tailscale?"
	description="The node leaves your Tailscale network until you sign in again.{losesPage}"
	submit="Sign out"
	destructive
	action={(form) => send("/api/v1/tailscale/logout", form)}
/>
<FormDialog
	bind:open={() => dialog === "off", only("off")}
	title="Turn off Tailscale?"
	description="It stays signed in for when you turn it on again.{losesPage}"
	submit="Turn off"
	destructive
	action={(form) => send("/api/v1/tailscale/off", form)}
/>

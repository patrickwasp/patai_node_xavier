<!-- The two steps: add the key to an app (its QR on a computer, a link to the app on a phone, or typed), then a code. -->
<script lang="ts">
	import Copy from "@lucide/svelte/icons/copy"
	import Smartphone from "@lucide/svelte/icons/smartphone"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { copyText } from "#lib/browser.ts"
	import { grouped, type Started } from "#lib/twostep.ts"
	import CodeField from "./CodeField.svelte"
	import Qr from "./Qr.svelte"

	let { started }: { started: Started } = $props()
	let copied = $state(false)
</script>

<ol class="grid gap-4">
	<li class="grid gap-2.5">
		<span class="text-xs text-muted-foreground md:hidden">1. Add it to your authenticator app.</span>
		<span class="hidden text-xs text-muted-foreground md:block">1. Scan this with your authenticator app.</span>
		<a
			href={started.uri}
			class="inline-flex min-h-10 items-center justify-center gap-2 rounded-lg border bg-card px-3 text-sm font-medium hover:bg-muted md:hidden"
		>
			<Smartphone aria-hidden="true" class="size-4" />
			Add to authenticator
		</a>
		<div class="hidden justify-items-center md:grid">
			<Qr text={started.uri} />
		</div>
		<span class="text-xs text-muted-foreground">Or type this key in it:</span>
		<div class="flex items-center justify-between gap-2 rounded-lg border bg-muted py-1.5 pr-1.5 pl-3">
			<code class="font-mono text-xs [overflow-wrap:anywhere] [word-spacing:2px]">{grouped(started.secret)}</code>
			<Button
				type="button"
				size="icon-sm"
				variant="ghost"
				aria-label={copied ? "Copied" : "Copy the key"}
				onclick={async () => (copied = await copyText(started.secret))}
			>
				<Copy aria-hidden="true" />
			</Button>
		</div>
	</li>
	<li class="grid gap-2.5">
		<span class="text-xs text-muted-foreground">2. Type the code it shows.</span>
		<CodeField />
	</li>
</ol>

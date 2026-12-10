// A usage page's view, kept in its address (lib/usage.ts, readView): a change is a navigation to the same page, so its
// load waits for the new view's numbers while the old ones stay on show, and the page changes once they're in. The
// choice shows as made at once.
import { goto } from "$app/navigation"
import { navigating, page } from "$app/state"
import { readView, viewHref, type Query, type View } from "#lib/usage.ts"

export class PageView {
	/** The view on show, with its numbers. */
	shown = $derived(readView(page.url.searchParams))
	/** The view chosen: the one on its way, if one is. */
	chosen = $derived(readView(this.target.searchParams))

	private get target(): { pathname: string; search: string; searchParams: Query } {
		const to = navigating.to?.url
		return to && to.pathname === page.url.pathname ? to : page.url
	}

	change = (next: Partial<View>) => {
		const target = this.target
		const href = viewHref(target, { ...this.chosen, ...next })
		if (href !== target.pathname + target.search) void goto(href, { replace: true, reset: false })
	}
}

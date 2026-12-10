// The GETs each usage page shows, for its view. Escaped as the node fills a page's first GETs (lib/routes.ts), so the
// default view's are the very paths the page came with: each page's +page.ts lists those as _gets.
import { queryEscape } from "#lib/routes.ts"
import { kindOf, periodQuery, placeFilter, type Subject, type View } from "#lib/usage.ts"

export const PEOPLE = "/api/v1/people"

export type OverviewPaths = { list: string; chart: string | null; people: string }

/** The console's Usage page: the period's rows by app, who, model and where, and its tokens by day or month. */
export function overviewPaths(view: View): OverviewPaths {
	const monthly = view.period === "12m"
	const where = placeFilter(view.where)
	return {
		list: `/api/v1/usage?${periodQuery(view.period)}&by=app,who,model,where${where}`,
		chart:
			view.period === "1" ? null : `/api/v1/usage?${periodQuery(view.period)}&by=${monthly ? "month" : "day"},${view.split}${where}`,
		people: PEOPLE,
	}
}

export type DetailPaths = { named: string; list: string; chart: string | null; people: string }

/** A page of one app, who or model: who or what it is from the last 13 months, whatever the period, then the period's
 * rows and its tokens by day or month, split by who for an app and by app for the rest. */
export function detailPaths(subject: Subject, view: View): DetailPaths {
	const kind = kindOf(subject)
	const filter = [
		subject.app && `app=${queryEscape(subject.app)}`,
		subject.who && `who=${queryEscape(subject.who)}`,
		subject.model && `model=${queryEscape(subject.model)}`,
	]
		.filter(Boolean)
		.join("&")
	const where = kind !== "model" ? placeFilter(view.where) : ""
	const monthly = view.period === "12m"
	const split = kind === "app" ? "who" : "app"
	return {
		named: `/api/v1/usage?months=13&by=${kind === "who" ? "who,app" : kind === "model" ? "model,where" : "app"}&${filter}`,
		list: `/api/v1/usage?${periodQuery(view.period)}&by=app,who,part,model,where&${filter}${where}`,
		chart:
			view.period === "1"
				? null
				: `/api/v1/usage?${periodQuery(view.period)}&by=${monthly ? "month" : "day"},${split}&${filter}${where}`,
		people: PEOPLE,
	}
}

export type Span = "1" | "30"

/** A person's own use on Account: today or the last 30 days by app and model, and the 30 days by day. */
export function ownPaths(span: Span): { list: string; chart: string | null } {
	return {
		list: `/_patai/api/usage?days=${span}&by=app,model,where`,
		chart: span === "30" ? "/_patai/api/usage?days=30&by=day" : null,
	}
}

/** Every path of a set, to wait for. */
export const all = (paths: Record<string, string | null>) =>
	Object.values(paths).filter((path): path is string => path !== null)

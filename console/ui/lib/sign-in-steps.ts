/** What a sign-in answers the node's sign-in page (internal/api/accounts.go, signedIn). */
export type SignedIn = {
  person: { name: string; role: string }
  must_change_password: boolean
  recovery_codes?: string[]
  /** Owners require two-step sign-in of them and they haven't it: set up before anything else. */
  two_step_setup?: boolean
}

/** A password sign-in of someone with an authenticator: a ticket for the code, and wrong codes since they last signed
 * in (internal/api/twostep.go, askSecondStep). */
export type SecondStep = { second_step: "code" | "next_code"; ticket: string; wrong_codes?: number }

export const asksForCode = (answer: SignedIn | SecondStep): answer is SecondStep => "second_step" in answer

/**
 * Where the sign-in page goes after a sign-in. An owner's recovery codes come first, before a new password: the node
 * gives them once and counts them as given, while a password still to choose waits for the next visit, so a tab closed
 * between the two loses nothing. Two-step sign-in that owners require comes after the password, as the node asks.
 */
export function afterSignIn(result: SignedIn): "codes" | "choose" | "setup" | "leave" {
  if (result.recovery_codes?.length) return "codes"
  return afterCodes(result)
}

/** Where it goes once the owner has saved their codes, or when there were none. */
export function afterCodes(result: SignedIn): "choose" | "setup" | "leave" {
  if (result.must_change_password) return "choose"
  return result.two_step_setup ? "setup" : "leave"
}

import type * as c from "@/api/contract"

/** Sharable is a service the new workspace could share, and who runs it on the same branch now. */
export interface Sharable {
  service: c.TemplateService
  ref: string
  /** instance is the shared instance already running it, with the workspaces that use it. */
  instance?: c.SharedInstance
  /** owners are workspaces of the template that run their own copy on the same branch. */
  owners: string[]
}

/**
 * sharable lists the services worth offering to share: of those the template marks shareable, the ones another
 * workspace already runs on the branch the new one would take, and those the template shares anyway. refs is the
 * branch each repo would take; a checkout path matches nothing, since it is nobody else's.
 */
export function sharable(
  template: c.TemplateSummary,
  refs: Record<string, string>,
  workspaces: c.Workspace[],
  instances: c.SharedInstance[]
): Sharable[] {
  const out: Sharable[] = []

  for (const s of template.services.filter((x) => x.shareable)) {
    // An image service has no source: one instance per image, whatever refs the workspace picks.
    const ref = s.image ?? (s.repo in refs ? refs[s.repo] : "")
    const instance = instances.find((i) => i.template === template.name && i.service === s.name && i.ref === ref)
    const owners = workspaces
      .filter(
        (w) =>
          w.template === template.name &&
          w.services.some((ws) => ws.name === s.name && ws.shared === undefined) &&
          (s.image !== undefined || w.sources.some((src) => src.repo === s.repo && src.ref === ref))
      )
      .map((w) => w.name)

    if (s.shared || instance !== undefined || owners.length > 0) {
      out.push({ service: s, ref, instance, owners })
    }
  }

  return out
}

/** shareSummary is who runs a sharable service on its branch, short enough for a table cell. */
export function shareSummary(s: Sharable) {
  if (s.instance) {
    const users = s.instance.users.join(", ")

    return users ? `joins the copy ${users} shares` : "joins the shared copy"
  }

  if (s.owners.length > 0) {
    return `${s.owners.join(", ")} ${s.owners.length === 1 ? "runs" : "run"} it on ${s.ref}`
  }

  return "the template shares it"
}

/**
 * shareNotice says, in a few sentences, where a sharable service runs on its branch now and what sharing it does: join
 * the running shared instance, or start one that the next workspaces on the branch can join.
 */
export function shareNotice(s: Sharable) {
  const name = s.service.name
  const cost = "Sharing saves its memory, but every workspace sees the same data."

  if (s.instance) {
    const users = s.instance.users.join(", ")

    return `A shared ${name} on ${s.ref} already runs${users ? `, used by ${users}` : ""}. Join it instead of starting a copy of your own? ${cost}`
  }

  if (s.owners.length > 0) {
    const who = `${s.owners.join(", ")} ${s.owners.length === 1 ? "runs its own" : "run their own"} ${name} on ${s.ref}`

    return `${who}. Start a shared one instead, which later workspaces on ${s.ref} can join? ${cost}`
  }

  return `The template shares ${name} by default; the first workspace on ${s.ref} starts it. ${cost}`
}

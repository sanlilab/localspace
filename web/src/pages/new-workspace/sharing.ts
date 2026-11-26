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
 * sharable lists the services worth sharing: those another workspace of the template already runs on the branch the
 * new one would take, and those the template shares anyway. refs is the branch each repo would take; a checkout path
 * matches nothing, since it is nobody else's.
 */
export function sharable(
  template: c.TemplateSummary,
  refs: Record<string, string>,
  workspaces: c.Workspace[],
  instances: c.SharedInstance[]
): Sharable[] {
  const out: Sharable[] = []

  for (const s of template.services) {
    const ref = refs[s.repo] ?? ""
    const instance = instances.find((i) => i.template === template.name && i.service === s.name && i.ref === ref)
    const owners = workspaces
      .filter(
        (w) =>
          w.template === template.name &&
          w.services.some((ws) => ws.name === s.name && ws.shared === undefined) &&
          w.sources.some((src) => src.repo === s.repo && src.ref === ref)
      )
      .map((w) => w.name)

    if (s.shared || instance !== undefined || owners.length > 0) {
      out.push({ service: s, ref, instance, owners })
    }
  }

  return out
}

/** whoRuns says where a sharable service runs now, in a few words. */
export function whoRuns(s: Sharable) {
  if (s.instance) {
    const users = s.instance.users.join(", ")

    return `shared instance ${s.service.name}@${s.ref} already runs${users ? `, used by ${users}` : ""}`
  }

  if (s.owners.length > 0) {
    return `${s.owners.join(", ")} ${s.owners.length === 1 ? "runs its own copy" : "run their own copies"} on ${s.ref}`
  }

  return "the template shares it"
}

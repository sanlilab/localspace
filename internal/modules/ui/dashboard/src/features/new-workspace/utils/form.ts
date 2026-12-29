import { z } from "zod"

import type * as c from "@/types/api"
import { DepsWithout } from "@/types/api"
import { only } from "@/utils/selection.util"
import {
  autoChoice,
  hasSources,
  localWhere,
  remoteRequest,
  remoteWhere,
  templateChoice,
  type UnitChoice,
} from "@/utils/remote-pick"

/** The template's own isolation choice, sent as no override. */
export const byTemplate = "template"
const unitChoice = z.object({ where: z.string(), url: z.string(), attrs: z.record(z.string(), z.string()) })
const envLine = /^[^.=\s]+\.[^=\s]+=.*$/u

function lines(text: string) {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "")
}

const fields = z.object({
  // What the workspaces are made from, a template or a profile, and the one picked of each.
  from: z.enum(["template", "profile"]),
  template: z.string(),
  profile: z.string(),
  // The core's workspace name rule (internal/core/workspace.go).
  name: z
    .string()
    .regex(/^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$/u, "Letters, digits, dots, dashes and underscores; up to 63"),
  match: z.string(),
  // The core's development context rule (internal/core/context.go); empty takes the match word.
  context: z
    .string()
    .regex(/^([A-Za-z0-9][A-Za-z0-9._-]{0,62})?$/u, "Letters, digits, dots, dashes and underscores; up to 63"),
  // The services of the template that the workspace does not get.
  omit: z.array(z.string()),
  // Keyed by repo, resource and service; a field the user never touched has no entry.
  picks: z.record(z.string(), z.string().optional()),
  isolation: z.record(z.string(), z.string().optional()),
  shared: z.record(z.string(), z.boolean().optional()),
  // Where each service and resource runs, by name; one the user never touched has no entry and runs as the template
  // says.
  remote: z.record(z.string(), unitChoice.optional()),
  // What each external part with sources reaches, by part name; one the user never touched is left to its sources.
  external: z.record(z.string(), unitChoice.optional()),
  env: z.string().refine((v) => lines(v).every((l) => envLine.test(l)), "One service.KEY=value per line"),
  start: z.boolean(),
})

export type Form = z.infer<typeof fields>

/** always runs a check although another field is wrong too, so that both messages show. */
const always = { when: () => true }

export const schema = fields
  .refine((f) => f.from !== "template" || f.template !== "", {
    path: ["template"],
    error: "Pick a template",
    ...always,
  })
  .refine((f) => f.from !== "profile" || f.profile !== "", { path: ["profile"], error: "Pick a profile", ...always })

/** whereOf is where a unit runs by the form: what was chosen, else what the template says. */
export function whereOf(form: Pick<Form, "remote">, unit: string, defaultRemote: string | undefined): UnitChoice {
  return form.remote[unit] ?? templateChoice(defaultRemote)
}

/** runsHere says a unit runs on this machine by the form, not on a remote. */
export function runsHere(form: Pick<Form, "remote">, unit: string, defaultRemote: string | undefined) {
  return whereOf(form, unit, defaultRemote).where === localWhere
}

/** envOf is the env that the form's lines set, by service. */
function envOf(form: Form) {
  const env: c.NewRequest["env"] = {}
  for (const line of lines(form.env)) {
    const [target, value] = [line.slice(0, line.indexOf("=")), line.slice(line.indexOf("=") + 1)]
    const [service, key] = [target.slice(0, target.indexOf(".")), target.slice(target.indexOf(".") + 1)]
    env[service] = { ...env[service], [key]: value }
  }

  return env
}

/** picksOf are the branches, remotes and sources that the form picks for what a workspace gets of a template. */
function picksOf(form: Form, part: c.TemplateSummary) {
  const picks: Record<string, string> = {}
  for (const repo of part.repos) {
    const ref = form.picks[repo]?.trim()
    if (ref) {
      picks[repo] = ref
    }
  }

  const defaults = Object.fromEntries([...part.services, ...part.resources].map((u) => [u.name, u.defaultRemote]))
  const remote = remoteRequest(
    Object.fromEntries(Object.entries(form.remote).filter(([unit]) => unit in defaults)),
    (unit) => templateChoice(defaults[unit])
  )

  const sources = new Set((part.external ?? []).filter((e) => hasSources(e)).map((e) => e.name))
  const external = remoteRequest(
    Object.fromEntries(Object.entries(form.external).filter(([name]) => sources.has(name))),
    () => autoChoice
  )

  return { picks: { ...picks, ...remote.picks, ...external.picks }, attrs: remote.attrs }
}

/** defaultPicks keep the services of a workspace on the default remotes that the template gives them. */
function defaultPicks(part: c.TemplateSummary) {
  return Object.fromEntries(
    part.services.flatMap((s) => (s.defaultRemote ? [[s.name, remoteWhere(s.defaultRemote)]] : []))
  )
}

/** isolationOf is how the resources of a workspace keep their data where the form says other than the template. */
function isolationOf(form: Form, part: c.TemplateSummary) {
  const isolation: Record<string, c.Isolation> = {}
  for (const r of part.resources) {
    const choice = form.isolation[r.name]
    // A resource that runs elsewhere has no isolation.
    if (choice !== undefined && choice !== byTemplate && runsHere(form, r.name, r.defaultRemote)) {
      isolation[r.name] = choice
    }
  }

  return isolation
}

/** sharingOf are the services that the workspace shares, or keeps for itself, unlike the template. */
function sharingOf(form: Form, part: c.TemplateSummary, offered: string[]) {
  const share: string[] = []
  const own: string[] = []
  for (const s of part.services) {
    // A service that runs elsewhere is neither shared nor its own copy.
    if (!runsHere(form, s.name, s.defaultRemote)) {
      continue
    }

    const shared = offered.includes(s.name) ? (form.shared[s.name] ?? s.shared) : s.shared
    if (shared && !s.shared) {
      share.push(s.name)
    } else if (!shared && s.shared) {
      own.push(s.name)
    }
  }

  return { share, own }
}

/**
 * request turns the form into `lo new`'s request for the chosen template: only what differs from the template is
 * sent, and choices left from another template are dropped. offered names the services the form offered to share on
 * the branches picked last; a box ticked for a branch since changed shares nothing. When services are
 * left out it names the others; the form showed what those need, so lo asks nothing. lo runs a service that a request
 * names here, so the request also says which of them the form left on their default remote.
 */
export function request(form: Form, whole: c.TemplateSummary, offered: string[]): c.NewRequest {
  const template = only(whole, form.omit)
  const partial = template.services.length < whole.services.length
  const { picks, attrs } = picksOf(form, template)

  return {
    name: form.name,
    template: form.template,
    services: partial ? template.services.map((s) => s.name) : undefined,
    deps: partial ? DepsWithout : undefined,
    match: form.match.trim(),
    context: form.context.trim(),
    picks: partial ? { ...defaultPicks(template), ...picks } : picks,
    attrs,
    isolation: isolationOf(form, template),
    ...sharingOf(form, template, offered),
    env: envOf(form),
    allowDomains: false,
  }
}

/** merged is the entries of all the records in one. */
function merged<T>(records: Record<string, T>[]): Record<string, T> {
  return Object.fromEntries(records.flatMap((r) => Object.entries(r)))
}

/**
 * profileRequest turns the form into `lo new --profile`'s request. It holds the choices for all the workspaces: lo gives
 * each to the ones that have what it names.
 */
export function profileRequest(form: Form, parts: c.TemplateSummary[]) {
  const choices = parts.map((part) => picksOf(form, part))

  return {
    name: form.name,
    match: form.match.trim(),
    picks: merged(choices.map((x) => x.picks)),
    attrs: merged(choices.map((x) => x.attrs)),
    isolation: merged(parts.map((part) => isolationOf(form, part))),
    share: [],
    own: [],
    env: envOf(form),
    allowDomains: false,
  }
}

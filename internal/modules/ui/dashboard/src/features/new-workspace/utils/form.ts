import { z } from "zod"

import type * as c from "@/types/api"

/** The template's own isolation choice, sent as no override. */
export const byTemplate = "template"
const envLine = /^[^.=\s]+\.[^=\s]+=.*$/u

function lines(text: string) {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "")
}

export const schema = z.object({
  template: z.string().min(1, "Pick a template"),
  // The core's workspace name rule (internal/core/workspace.go).
  name: z
    .string()
    .regex(/^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$/u, "Letters, digits, dots, dashes and underscores; up to 63"),
  match: z.string(),
  // Keyed by repo, resource and service; a field the user never touched has no entry.
  picks: z.record(z.string(), z.string().optional()),
  isolation: z.record(z.string(), z.string().optional()),
  shared: z.record(z.string(), z.boolean().optional()),
  env: z.string().refine((v) => lines(v).every((l) => envLine.test(l)), "One service.KEY=value per line"),
  start: z.boolean(),
})

export type Form = z.infer<typeof schema>

/**
 * request turns the form into `lo new`'s request for the chosen template: only what differs from the template is
 * sent, and choices left from another template are dropped. offered names the services the form offered to share on
 * the branches picked last; a box ticked for a branch since changed shares nothing.
 */
export function request(form: Form, template: c.TemplateSummary, offered: string[]): c.NewRequest {
  const env: Record<string, Record<string, string>> = {}
  for (const line of lines(form.env)) {
    const [target, value] = [line.slice(0, line.indexOf("=")), line.slice(line.indexOf("=") + 1)]
    const [service, key] = [target.slice(0, target.indexOf(".")), target.slice(target.indexOf(".") + 1)]
    env[service] = { ...env[service], [key]: value }
  }

  const picks: Record<string, string> = {}
  for (const repo of template.repos) {
    const ref = form.picks[repo]?.trim()
    if (ref) {
      picks[repo] = ref
    }
  }

  const isolation: Record<string, c.Isolation> = {}
  for (const r of template.resources) {
    const choice = form.isolation[r.name]
    if (choice !== undefined && choice !== byTemplate) {
      isolation[r.name] = choice
    }
  }

  const share: string[] = []
  const own: string[] = []
  for (const s of template.services) {
    const shared = offered.includes(s.name) ? (form.shared[s.name] ?? s.shared) : s.shared
    if (shared && !s.shared) {
      share.push(s.name)
    } else if (!shared && s.shared) {
      own.push(s.name)
    }
  }

  return {
    name: form.name,
    template: form.template,
    match: form.match.trim(),
    picks,
    isolation,
    share,
    own,
    env,
    allowDomains: false,
  }
}

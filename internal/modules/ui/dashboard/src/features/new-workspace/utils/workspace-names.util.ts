import type * as c from "@/types/api"

/** workspaceNames are the names of the workspaces of a profile, as the core gives them (internal/core/profile.go). */
export function workspaceNames(name: string, parts: c.TemplateSummary[]) {
  return parts.length > 1 ? parts.map((t) => `${name}-${t.name}`) : [name]
}

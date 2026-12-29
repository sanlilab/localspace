import { useDeferredValue } from "react"
import { useWatch, type Control } from "react-hook-form"

import { useProfiles } from "@/api/profiles.hook"
import { useTemplates } from "@/api/templates"
import { useSharedInstances, useWorkspaces } from "@/api/workspaces"
import { useBranches } from "@/features/new-workspace/api/create-workspace"
import { runsHere, type Form } from "@/features/new-workspace/utils/form"
import type { Plan } from "@/features/new-workspace/utils/plan.types"
import { sharable } from "@/features/new-workspace/utils/sharing"
import type * as c from "@/types/api"
import { partsOf, servicesOf, usable } from "@/utils/profile-parts.util"
import { only } from "@/utils/selection.util"

/**
 * usePlan is what the form makes with its values now, undefined until a template or a profile is picked, with what the
 * form offers to pick and the branches of the repositories.
 */
export function usePlan(control: Control<Form>) {
  const templates = useTemplates()
  const profiles = useProfiles()
  const workspaces = useWorkspaces()
  const shared = useSharedInstances()
  const [from, template, profile, match, picks, omit, remote] = useWatch({
    control,
    name: ["from", "template", "profile", "match", "picks", "omit", "remote"],
  })

  const valid = (templates.data ?? []).filter((t) => t.problems === 0)
  const makeable = (profiles.data ?? []).filter((p) => usable(p, valid))
  const chosen = valid.find((t) => t.name === template)
  const chosenProfile = makeable.find((p) => p.name === profile)
  const here = (s: c.TemplateService) => runsHere({ remote }, s.name, s.defaultRemote)
  const parts =
    from === "profile" ? chosenProfile && partsOf(chosenProfile, valid, here) : chosen && [only(chosen, omit)]

  // The branches follow the match word as it is typed, a step behind so typing stays quick.
  const word = useDeferredValue(match.trim())
  const branches = useBranches(parts?.map((t) => t.name) ?? [], word)

  const plan = (): Plan | undefined => {
    if (parts === undefined) {
      return undefined
    }

    if (from === "profile") {
      return chosenProfile && { from, profile: chosenProfile, parts, services: servicesOf(profile, parts, here) }
    }

    return (
      chosen && {
        from,
        template: chosen,
        parts,
        sharable: sharable(chosen, refsOf(branches.data, picks), workspaces.data ?? [], shared.data ?? []),
      }
    )
  }

  return {
    plan: plan(),
    templates: valid,
    profiles: makeable,
    profilesError: profiles.error,
    loading: templates.isPending,
    branches: branches.data,
    branchesLoading: branches.isPending,
  }
}

/** refsOf is the branch each repo takes: the one picked, else what an empty choice takes. */
function refsOf(branches: c.RepoBranches[], picks: Form["picks"]) {
  return Object.fromEntries(
    branches.map((b) => {
      const picked = picks[b.repo]?.trim() ?? ""

      return [b.repo, picked === "" ? b.default : picked]
    })
  )
}

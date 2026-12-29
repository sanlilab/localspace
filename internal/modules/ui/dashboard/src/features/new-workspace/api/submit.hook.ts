import { useNavigate } from "@tanstack/react-router"
import { toast } from "sonner"

import { useCreateFromProfile } from "@/features/new-workspace/api/create-from-profile.hook"
import { useCreateWorkspace } from "@/features/new-workspace/api/create-workspace"
import { profileRequest, request, type Form } from "@/features/new-workspace/utils/form"
import type { Plan } from "@/features/new-workspace/utils/plan.types"
import { andList } from "@/utils/names.util"

/**
 * useSubmit creates what the form asks for and leaves for it: the page of the workspace, or for a profile the list with
 * the workspaces of their context, which start meanwhile.
 */
export function useSubmit() {
  const navigate = useNavigate()
  const one = useCreateWorkspace()
  const all = useCreateFromProfile()

  const fromTemplate = (f: Form, plan: Plan & { from: "template" }) => {
    one.mutate(
      {
        request: request(
          f,
          plan.template,
          plan.sharable.map((o) => o.service.name)
        ),
        start: f.start,
      },
      {
        onSuccess: (created) => {
          // Declining the template's domains creates nothing.
          if (created === null) {
            return
          }

          const { workspace: w, started } = created
          toast.success(
            started ? `${w.name} is up` : f.start ? `${w.name} was created but not started` : `${w.name} created`
          )
          void navigate({ to: "/workspaces/$name", params: { name: w.name } })
        },
      }
    )
  }

  const fromProfile = (f: Form, plan: Plan & { from: "profile" }) => {
    all.mutate(
      { profile: plan.profile.name, request: profileRequest(f, plan.parts), start: f.start },
      {
        onSuccess: (made) => {
          if (made === null) {
            return
          }

          toast.success(`${andList(made.map((w) => w.name))} created`)
          void navigate({ to: "/", search: { context: f.name } })
        },
      }
    )
  }

  return {
    pending: one.isPending || all.isPending,
    error: one.error ?? all.error,
    submit: (f: Form, plan: Plan) => {
      // The message of a try with the other start would stay.
      one.reset()
      all.reset()

      if (plan.from === "template") {
        fromTemplate(f, plan)
      } else {
        fromProfile(f, plan)
      }
    },
  }
}

import { useStartContext } from "@/api/start-context.hook"
import { useWorkspaceChange } from "@/api/workspaces"
import { StartDeclined, useApproval } from "@/hooks/use-guarded-start"
import { api } from "@/lib/api-client"

interface FromProfile {
  profile: string
  request: Parameters<typeof api.createFromProfile>[1]
  start: boolean
}

/**
 * useCreateFromProfile is lo new --profile: a workspace of each template of the profile. It asks first when a template
 * has domains that this machine does not answer; declined, nothing is created and the result is null. With start they
 * also start, on their own, so that the caller does not wait for it and the user can leave the page.
 */
export function useCreateFromProfile() {
  const approve = useApproval()
  const startContext = useStartContext()

  return useWorkspaceChange(async ({ profile, request, start }: FromProfile) => {
    try {
      const made = await approve((allowDomains) => api.createFromProfile(profile, { ...request, allowDomains }))
      if (start) {
        startContext.mutate(request.name)
      }

      return made
    } catch (error) {
      if (error instanceof StartDeclined) {
        return null
      }

      throw error
    }
  })
}

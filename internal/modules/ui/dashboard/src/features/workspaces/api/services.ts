import { useQuery } from "@tanstack/react-query"

import { useWorkspaceChange } from "@/api/workspaces"
import { useAct } from "@/hooks/use-act"
import { useGuardedDown } from "@/hooks/use-guarded-down"
import { useGuardedUp } from "@/hooks/use-guarded-start"
import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"
import { withWarnings } from "@/utils/warnings"

/** useServiceActions start, stop and restart one service of a workspace, each reporting its outcome. */
export function useServiceActions(workspace: string, service: string) {
  const up = useGuardedUp()
  const down = useGuardedDown()

  return {
    up: useAct(
      () => up(workspace, [service]),
      (r) => withWarnings(r.failed.includes(service) ? `${service} failed` : `${service} is running`, r.warnings)
    ),
    down: useAct(
      () => down(workspace, [service]),
      () => `${service} stopped`
    ),
    restart: useAct(
      () => api.restartSome(workspace, [service]),
      (r) => (r.failed.includes(service) ? `${service} failed` : `${service} restarted`)
    ),
  }
}

/** useRestartServices restarts these services of a workspace in one down and one up. */
export function useRestartServices(workspace: string) {
  return useWorkspaceChange((services: string[]) => api.restartSome(workspace, services))
}

/** useEnv is a service's resolved env, as lo env; secrets stay masked unless reveal. It loads only when enabled. */
export function useEnv(workspace: string, service: string, reveal: boolean, enabled: boolean) {
  return useQuery({
    queryKey: keys.env(workspace, service, reveal),
    queryFn: () => api.env(workspace, service, reveal),
    enabled,
  })
}

/** useEditors lists the apps on this machine that open a service's directory; it loads only when enabled. */
export function useEditors(workspace: string, service: string, enabled: boolean) {
  return useQuery({
    queryKey: keys.editors(workspace, service),
    queryFn: () => api.editors(workspace, service),
    enabled,
    staleTime: 60_000,
  })
}

/** useOpenIn opens a service's directory in an app, reporting it. */
export function useOpenIn(workspace: string, service: string) {
  return useAct(
    (e: c.Editor) => api.openIn(workspace, service, e.id),
    (_, e) => `${service} opened in ${e.name}`
  )
}

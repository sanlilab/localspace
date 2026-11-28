import { ExternalLinkIcon, PlayIcon, RotateCwIcon, SquareIcon } from "lucide-react"

import type * as c from "@/types/api"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import { useServiceActions } from "@/features/workspaces/api/services"
import { EnvDialog } from "@/features/workspaces/components/env-dialog"
import { OpenIn } from "@/features/workspaces/components/open-in"
import { moving } from "@/utils/status"

export function ServiceActions({ workspace, service: s }: { workspace: string; service: c.ServiceState }) {
  const { up, down, restart } = useServiceActions(workspace, s.name)
  // A unit lo moves from anywhere, the CLI too, takes no action until it settles.
  const busy = up.isPending || down.isPending || restart.isPending || moving(s.status)
  const running = s.status === "running"

  return (
    <>
      {s.publicUrl && (
        <Button variant="outline" asChild>
          <a href={s.publicUrl} target="_blank" rel="noreferrer">
            <ExternalLinkIcon data-icon="inline-start" />
            Open
          </a>
        </Button>
      )}
      {!s.shared && <OpenIn workspace={workspace} service={s.name} labeled />}
      <EnvDialog workspace={workspace} service={s.name} labeled />
      {running ? (
        <>
          <Button
            title={s.nextUrl && `A restart moves it to ${s.nextUrl}, as the settings now say`}
            variant="outline"
            disabled={busy || Boolean(s.shared)}
            onClick={() => {
              restart.mutate()
            }}
          >
            {restart.isPending ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <RotateCwIcon data-icon="inline-start" className="text-amber-600" />
            )}
            {s.nextUrl ? "Restart to the new URL" : "Restart"}
          </Button>
          <Button
            variant="outline"
            disabled={busy}
            onClick={() => {
              down.mutate()
            }}
          >
            {down.isPending ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <SquareIcon data-icon="inline-start" className="text-red-600" />
            )}
            Stop
          </Button>
        </>
      ) : (
        <Button
          disabled={busy || Boolean(s.shared)}
          onClick={() => {
            up.mutate()
          }}
        >
          {up.isPending ? (
            <Spinner data-icon="inline-start" />
          ) : (
            <PlayIcon data-icon="inline-start" className="text-emerald-400" />
          )}
          Start
        </Button>
      )}
    </>
  )
}

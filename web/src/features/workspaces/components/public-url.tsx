import { useMutation, useQueryClient } from "@tanstack/react-query"
import { ArrowRightIcon, RotateCwIcon } from "lucide-react"
import { toast } from "sonner"

import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"
import { Alert, AlertAction, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"

const bare = (url: string) => url.replace(/^https?:\/\//u, "")

/**
 * PublicURL is the address a service answers at now, the one it started with; when the settings have changed since,
 * an amber arrow says where a restart moves it.
 */
export function PublicURL({ url, next, className }: { url: string; next?: string; className?: string }) {
  return (
    <span className={cn("flex min-w-0 items-center gap-1.5", className)}>
      <a href={url} target="_blank" rel="noreferrer" title={url} className="truncate text-sm hover:underline">
        {bare(url)}
      </a>
      {next !== undefined && (
        <Tooltip>
          <TooltipTrigger asChild>
            <span
              className="flex shrink-0 items-center text-amber-600 dark:text-amber-400"
              aria-label={`Moves to ${next} on restart`}
            >
              <ArrowRightIcon className="size-3.5" />
            </span>
          </TooltipTrigger>
          <TooltipContent>A restart moves it to {bare(next)}, as the settings now say</TooltipContent>
        </Tooltip>
      )}
    </span>
  )
}

/**
 * MovedNotice tells that some of a workspace's running services still answer at the addresses they started with,
 * because the public URL settings changed since, and restarts them onto the new ones.
 */
export function MovedNotice({ workspace }: { workspace: c.Workspace }) {
  const client = useQueryClient()
  const moved = workspace.services.filter((s) => s.nextUrl !== undefined && !s.shared)
  const restart = useMutation({
    mutationFn: () =>
      api.restartSome(
        workspace.name,
        moved.map((s) => s.name)
      ),
    onSuccess: () => {
      toast.success(`${workspace.name} answers at the new addresses`)
    },
    onError: (error) => {
      toast.error(error.message)
    },
    onSettled: () => {
      void client.invalidateQueries({ queryKey: keys.workspaces })
    },
  })

  if (moved.length === 0) {
    return null
  }

  return (
    <Alert className="border-amber-500/40 bg-amber-50 dark:bg-amber-500/10">
      <RotateCwIcon />
      <AlertTitle>The public URL settings changed</AlertTitle>
      <AlertDescription>
        {moved.map((s) => s.name).join(", ")} still {moved.length === 1 ? "answers" : "answer"} at the{" "}
        {moved.length === 1 ? "address it" : "addresses they"} started with, and the old addresses keep working. A
        restart moves {moved.length === 1 ? "it" : "them"} to the new ones and gives the new URLs in the env.
      </AlertDescription>
      <AlertAction>
        <Button
          size="sm"
          disabled={restart.isPending}
          onClick={() => {
            restart.mutate()
          }}
        >
          {restart.isPending ? <Spinner data-icon="inline-start" /> : <RotateCwIcon data-icon="inline-start" />}
          Restart {moved.length === 1 ? moved[0].name : `${String(moved.length)} services`}
        </Button>
      </AlertAction>
    </Alert>
  )
}

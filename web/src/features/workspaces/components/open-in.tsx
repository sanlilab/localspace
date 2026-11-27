import { useQuery } from "@tanstack/react-query"
import { BracesIcon, CodeIcon, FolderOpenIcon, SquareArrowOutUpRightIcon, TerminalIcon } from "lucide-react"
import { useState, type ReactNode } from "react"

import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"
import { tone } from "@/components/row-action"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { BusyIcon, Spinner } from "@/components/ui/spinner"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { useAct } from "@/hooks/use-act"
import { cn } from "@/lib/utils"

const kinds: { kind: string; label: string; icon: ReactNode }[] = [
  { kind: "ide", label: "IDEs", icon: <BracesIcon /> },
  { kind: "editor", label: "Editors", icon: <CodeIcon /> },
  { kind: "files", label: "Files", icon: <FolderOpenIcon /> },
  { kind: "terminal", label: "Terminals", icon: <TerminalIcon /> },
]

interface OpenInProps {
  workspace: string
  service: string
  /** labeled shows a button with its name, as in a page header; otherwise it is a row's icon. */
  labeled?: boolean
}

/**
 * OpenIn is lo edit as a menu: the service's directory opens in an IDE, an editor, the file manager or a terminal on
 * this machine. The JetBrains IDE made for the service's framework comes first, marked suggested.
 */
export function OpenIn({ workspace, service, labeled = false }: OpenInProps) {
  const [open, setOpen] = useState(false)
  const editors = useQuery({
    queryKey: keys.editors(workspace, service),
    queryFn: () => api.editors(workspace, service),
    enabled: open,
    staleTime: 60_000,
  })
  const openIn = useAct(
    (e: c.Editor) => api.openIn(workspace, service, e.id),
    (_, e) => `${service} opened in ${e.name}`
  )

  const trigger = labeled ? (
    <Button variant="outline">
      <BusyIcon busy={openIn.isPending} data-icon="inline-start">
        <SquareArrowOutUpRightIcon data-icon="inline-start" className={tone.open} />
      </BusyIcon>
      Open in
    </Button>
  ) : (
    <Button
      variant="ghost"
      size="icon-sm"
      aria-label={`Open ${service} in`}
      className={cn(tone.open, "hover:bg-muted")}
    >
      <BusyIcon busy={openIn.isPending}>
        <SquareArrowOutUpRightIcon />
      </BusyIcon>
    </Button>
  )

  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      {labeled ? (
        <DropdownMenuTrigger asChild>{trigger}</DropdownMenuTrigger>
      ) : (
        <Tooltip>
          <TooltipTrigger asChild>
            <DropdownMenuTrigger asChild>{trigger}</DropdownMenuTrigger>
          </TooltipTrigger>
          <TooltipContent>Open {service} in</TooltipContent>
        </Tooltip>
      )}
      <DropdownMenuContent align="end" className="w-60">
        <EditorItems
          editors={editors.data}
          error={editors.error?.message}
          onPick={(e) => {
            openIn.mutate(e)
          }}
        />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

interface EditorItemsProps {
  editors: c.Editor[] | undefined
  error: string | undefined
  onPick: (e: c.Editor) => void
}

function EditorItems({ editors, error, onPick }: EditorItemsProps) {
  if (error !== undefined) {
    return <DropdownMenuLabel className="font-normal text-destructive">{error}</DropdownMenuLabel>
  }

  if (editors === undefined) {
    return (
      <DropdownMenuLabel className="flex items-center gap-2 font-normal text-muted-foreground">
        <Spinner /> Looking for apps
      </DropdownMenuLabel>
    )
  }

  const groups = kinds
    .map((k) => ({ kind: k.kind, label: k.label, icon: k.icon, editors: editorsOf(editors, k.kind) }))
    .filter((g) => g.editors.length > 0)

  return groups.map((g, i) => (
    <DropdownMenuGroup key={g.kind}>
      {i > 0 && <DropdownMenuSeparator />}
      <DropdownMenuLabel>{g.label}</DropdownMenuLabel>
      {g.editors.map((e) => (
        <DropdownMenuItem
          key={e.id}
          onSelect={() => {
            onPick(e)
          }}
        >
          {g.icon}
          {e.name}
          {e.suggested === true && (
            <Badge variant="secondary" className="ml-auto">
              Suggested
            </Badge>
          )}
        </DropdownMenuItem>
      ))}
    </DropdownMenuGroup>
  ))
}

/** editorsOf are the editors of one kind, the suggested one first. */
function editorsOf(list: c.Editor[], kind: string) {
  return list.filter((e) => e.kind === kind).toSorted(bySuggested)
}

function bySuggested(a: c.Editor, b: c.Editor) {
  return Number(b.suggested === true) - Number(a.suggested === true)
}

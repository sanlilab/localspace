import { EyeIcon, EyeOffIcon, BracesIcon } from "lucide-react"
import { useState } from "react"
import { Skeleton } from "skullet/react"

import type * as c from "@/types/api"
import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { tone } from "@/components/row-action"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { useEnv } from "@/features/workspaces/api/services"
import { sampleEnv } from "@/lib/samples"
import { cn } from "cn"

/**
 * EnvDialog shows a service's resolved env, as `lo env`; secrets stay masked until revealed. labeled makes its button
 * an outlined "Env" button, as in a page's header, rather than a row's icon.
 */
/** Vars are the variables of an env, a page at a time. */
function Vars({ vars }: { vars: c.EnvVar[] }) {
  const paged = usePaged(vars)

  return (
    <div className="flex min-w-0 flex-col gap-3">
      {/* A plain scrolling box: Radix's ScrollArea takes its height from its parent, which a dialog does not fix, so a
          page of long values ran past the dialog's bottom. */}
      <div className="max-h-[60vh] overflow-y-auto rounded-md border">
        <Table>
          <TableBody>
            {paged.rows.map((v) => (
              <TableRow key={v.name}>
                <TableCell className="font-mono text-xs">{v.name}</TableCell>
                <TableCell className="font-mono text-xs break-all whitespace-normal">{v.value}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <Pager {...paged.pager} noun="variables" className="border-t-0 px-2 pt-0" />
    </div>
  )
}

export function EnvDialog({
  workspace,
  service,
  labeled = false,
}: {
  workspace: string
  service: string
  labeled?: boolean
}) {
  const [open, setOpen] = useState(false)
  const [reveal, setReveal] = useState(false)
  const env = useEnv(workspace, service, reveal, open)

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        setReveal(false)
      }}
    >
      {labeled ? (
        // In a page's header the button stands with Open in and Start, so it reads like them.
        <DialogTrigger asChild>
          <Button variant="outline">
            <BracesIcon data-icon="inline-start" className={tone.env} />
            Env
          </Button>
        </DialogTrigger>
      ) : (
        <Tooltip>
          <TooltipTrigger asChild>
            <DialogTrigger asChild>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`Env of ${service}`}
                className={cn(tone.env, "hover:bg-muted")}
              >
                <BracesIcon />
              </Button>
            </DialogTrigger>
          </TooltipTrigger>
          <TooltipContent>Env of {service}</TooltipContent>
        </Tooltip>
      )}
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Env of {service}</DialogTitle>
          <DialogDescription>What {service} starts with, references resolved.</DialogDescription>
        </DialogHeader>
        <Button
          variant="outline"
          size="sm"
          className="justify-self-start"
          onClick={() => {
            setReveal(!reveal)
          }}
        >
          {reveal ? <EyeOffIcon data-icon="inline-start" /> : <EyeIcon data-icon="inline-start" />}
          {reveal ? "Mask secrets" : "Reveal secrets"}
        </Button>
        <Skeleton data={env.data} sample={sampleEnv} label="Loading the env">
          {(vars) => <Vars vars={vars} />}
        </Skeleton>
      </DialogContent>
    </Dialog>
  )
}

import { useQuery } from "@tanstack/react-query"
import { EyeIcon, EyeOffIcon, VariableIcon } from "lucide-react"
import { useState } from "react"
import { Skeleton } from "skullet/react"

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
import { api, keys } from "@/lib/api-client"
import { sampleEnv } from "@/lib/samples"
import { cn } from "@/lib/utils"

/**
 * EnvDialog shows a service's resolved env, as `lo env`; secrets stay masked until revealed. labeled makes its button
 * an outlined "Env" button, as in a page's header, rather than a row's icon.
 */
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
  const env = useQuery({
    queryKey: keys.env(workspace, service, reveal),
    queryFn: () => api.env(workspace, service, reveal),
    enabled: open,
  })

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
            <VariableIcon data-icon="inline-start" className={tone.env} />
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
                <VariableIcon />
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
          {(vars) => (
            // A plain scrolling box: Radix's ScrollArea takes its height from its parent, which a dialog does not
            // fix, so a long env ran past the dialog's bottom.
            <div className="max-h-[60vh] overflow-y-auto rounded-md border">
              <Table>
                <TableBody>
                  {vars.map((v) => (
                    <TableRow key={v.name}>
                      <TableCell className="font-mono text-xs">{v.name}</TableCell>
                      <TableCell className="font-mono text-xs break-all whitespace-normal">{v.value}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </Skeleton>
      </DialogContent>
    </Dialog>
  )
}

import type { ReactNode } from "react"

import { Button } from "@/components/ui/button"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"

/** Tones color a row's actions by what they do, the same in every table. */
export const tone = {
  start: "text-emerald-600",
  restart: "text-amber-600",
  stop: "text-red-600",
  reset: "text-red-600",
  logs: "text-sky-600",
  history: "text-indigo-600",
  env: "text-violet-600",
  open: "text-teal-600",
}

/** RowAction is a table row's icon button with its name as a tooltip. */
export function RowAction(props: {
  label: string
  tone: string
  disabled?: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={props.label}
          className={cn(props.tone, "hover:bg-muted")}
          disabled={props.disabled}
          onClick={props.onClick}
        >
          {props.children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{props.label}</TooltipContent>
    </Tooltip>
  )
}

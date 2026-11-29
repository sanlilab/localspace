import type { ReactNode } from "react"

import { Badge } from "@/components/ui/badge"

/** Tone is a tag's color: ok for good news, the rest for what a template, service or resource is or offers. */
export type Tone = "ok" | "bad" | "sky" | "violet" | "amber" | "emerald" | "teal"

export const toneClass: Record<Tone, string> = {
  ok: "border-emerald-600/30 bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-400",
  bad: "border-red-600/30 bg-red-50 text-red-700 dark:bg-red-950/40 dark:text-red-400",
  sky: "border-sky-600/30 bg-sky-50 text-sky-700 dark:bg-sky-950/40 dark:text-sky-400",
  violet: "border-violet-600/30 bg-violet-50 text-violet-700 dark:bg-violet-950/40 dark:text-violet-400",
  amber: "border-amber-600/30 bg-amber-50 text-amber-700 dark:bg-amber-950/40 dark:text-amber-400",
  emerald: "border-emerald-600/30 bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-400",
  teal: "border-teal-600/30 bg-teal-50 text-teal-700 dark:bg-teal-950/40 dark:text-teal-400",
}

/** Signal is a tone that says how something is doing: well, on its way, or in trouble. */
export type Signal = Extract<Tone, "ok" | "amber" | "bad">

/** signalText colors a word or a number by its signal. */
export const signalText: Record<Signal, string> = {
  ok: "text-emerald-600 dark:text-emerald-400",
  amber: "text-amber-600 dark:text-amber-400",
  bad: "text-red-600 dark:text-red-400",
}

/** signalDot colors the dot that marks a status by its signal. */
export const signalDot: Record<Signal, string> = {
  ok: "bg-emerald-500",
  amber: "bg-amber-500",
  bad: "bg-red-500",
}

/** Tag is a small badge in a tone. */
export function Tag({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <Badge variant="outline" className={toneClass[tone]}>
      {children}
    </Badge>
  )
}

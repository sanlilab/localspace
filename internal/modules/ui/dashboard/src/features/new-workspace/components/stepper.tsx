import { CheckIcon } from "lucide-react"

import { cn } from "cn"

interface StepperProps {
  steps: string[]
  current: number
  /** onStep goes back to a step already passed; steps ahead open only through Next, which checks the fields. */
  onStep: (step: number) => void
}

/** Stepper shows a form's steps in order: those done ticked, the current one marked, the rest ahead. */
export function Stepper({ steps, current, onStep }: StepperProps) {
  return (
    <ol className="flex items-center gap-3">
      {steps.map((title, i) => {
        const done = i < current

        return (
          <li key={title} className="flex flex-1 items-center gap-3 last:flex-none">
            <button
              type="button"
              disabled={!done}
              aria-current={i === current ? "step" : undefined}
              className="flex items-center gap-2 text-sm disabled:cursor-default"
              onClick={() => {
                onStep(i)
              }}
            >
              <span
                className={cn(
                  "flex size-7 items-center justify-center rounded-full border text-xs font-medium",
                  done && "border-emerald-600 bg-emerald-600 text-white",
                  i === current && "border-foreground bg-foreground text-background",
                  i > current && "text-muted-foreground"
                )}
              >
                {done ? <CheckIcon className="size-4" /> : i + 1}
              </span>
              <span
                className={cn(
                  i === current ? "font-medium" : "text-muted-foreground max-sm:sr-only",
                  done && "hover:underline"
                )}
              >
                {title}
              </span>
            </button>
            {i < steps.length - 1 && <span className={cn("h-px flex-1 bg-border", done && "bg-emerald-600")} />}
          </li>
        )
      })}
    </ol>
  )
}

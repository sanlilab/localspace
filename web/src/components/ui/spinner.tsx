import { cn } from "cn"
import { Loader2Icon } from "lucide-react"
import type { ComponentProps, ReactNode } from "react"

/** Spinner is the plain loading state of buttons, toasts and lists; the header's logo has its own busy state. */
function Spinner({ className, ...props }: ComponentProps<"svg">) {
  return (
    <Loader2Icon
      data-slot="spinner"
      role="status"
      aria-label="Loading"
      className={cn("size-4 animate-spin", className)}
      {...props}
    />
  )
}

/** BusyIcon stands in for an action's icon: the spinner while busy, the icon again when it is done. */
function BusyIcon({ busy, children, ...props }: { busy: boolean; children?: ReactNode } & ComponentProps<"svg">) {
  return busy ? <Spinner {...props} /> : children
}

export { BusyIcon, Spinner }

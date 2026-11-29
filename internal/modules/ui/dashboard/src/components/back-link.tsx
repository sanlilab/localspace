import { createLink } from "@tanstack/react-router"
import { ArrowLeftIcon } from "lucide-react"
import type { ComponentProps } from "react"

function BackAnchor({ children, ...props }: ComponentProps<"a">) {
  return (
    <a {...props} className="flex items-center gap-1.5 self-start text-sm text-muted-foreground hover:text-foreground">
      <ArrowLeftIcon className="size-4" />
      {children}
    </a>
  )
}

/** BackLink is the link at the top of a page that leads back to the page it sits under. */
export const BackLink = createLink(BackAnchor)

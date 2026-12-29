import { Link } from "@tanstack/react-router"
import { LayoutTemplateIcon } from "lucide-react"

import { Folded } from "@/components/folded.block"
import { Badge } from "@/components/ui/badge"

/** TemplateTags are the templates of a profile, each a link to its page. */
export function TemplateTags({ templates }: { templates: string[] }) {
  return (
    <Folded names={templates}>
      {(name) => (
        <Badge variant="outline" asChild>
          <Link to="/templates/$name" params={{ name }}>
            <LayoutTemplateIcon />
            {name}
          </Link>
        </Badge>
      )}
    </Folded>
  )
}

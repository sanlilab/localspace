import { Link } from "@tanstack/react-router"
import { LayersIcon } from "lucide-react"

import { Folded } from "@/components/folded.block"
import { Badge } from "@/components/ui/badge"

/** ProfileTags are the profiles of a service, each a link to its page. */
export function ProfileTags({ profiles }: { profiles: string[] }) {
  return (
    <Folded names={profiles}>
      {(name) => (
        <Badge variant="outline" asChild>
          <Link to="/profiles/$name" params={{ name }}>
            <LayersIcon />
            {name}
          </Link>
        </Badge>
      )}
    </Folded>
  )
}

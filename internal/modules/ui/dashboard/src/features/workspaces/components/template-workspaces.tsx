import { useWorkspaces } from "@/api/workspaces"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { WorkspaceTable } from "@/features/workspaces/components/workspaces-table"

/** TemplateWorkspaces lists the workspaces made from a template, as the workspaces page does. */
export function TemplateWorkspaces({ template }: { template: string }) {
  const workspaces = useWorkspaces()
  const users = (workspaces.data ?? []).filter((w) => w.template === template)

  return (
    <Card>
      <CardHeader>
        <CardTitle>Workspaces</CardTitle>
        <CardDescription>Copies of the template on this machine, with what they use now.</CardDescription>
      </CardHeader>
      <CardContent>
        {users.length === 0 ? (
          <p className="text-sm text-muted-foreground">None yet.</p>
        ) : (
          <WorkspaceTable workspaces={users} />
        )}
      </CardContent>
    </Card>
  )
}

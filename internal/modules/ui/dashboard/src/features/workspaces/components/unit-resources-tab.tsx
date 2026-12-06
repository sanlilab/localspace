import type * as c from "@/types/api"
import { EmptyState } from "@/components/empty-state"
import { ResourcesTab } from "@/features/workspaces/components/resources-tab"
import { ExternalUsersTable, UsersTable } from "@/features/workspaces/components/users-table"

/**
 * UsesTab is what a service stores its data in: the workspace's resources tables narrowed to the resources its env
 * refers to or it mounts, with the variables each is reached through. The services it refers to are in RefersToTab.
 */
export function UsesTab({ workspace, service }: { workspace: c.Workspace; service: c.ServiceState }) {
  const uses = service.uses ?? []

  if (uses.length === 0) {
    return (
      <EmptyState title="No resources">
        {service.name} refers to no database, cache or volume in its env, and mounts none.
        {(service.refers ?? []).length > 0 ? " The services it refers to are in the Refers to tab." : ""}
      </EmptyState>
    )
  }

  return (
    <ResourcesTab
      workspace={workspace}
      resources={workspace.resources.filter((r) => uses.some((u) => u.resource === r.name))}
      uses={uses}
    />
  )
}

/**
 * RefersToTab are the services a service refers to in its env or the template's depends_on, each with the variables
 * it reads, whether a shared instance runs it, and how it is doing. A reference is an address the service knows, not
 * an order to start in: two services can refer to each other. Only depends_on orders the start.
 */
export function RefersToTab({ workspace, service }: { workspace: c.Workspace; service: c.ServiceState }) {
  const refers = service.refers ?? []

  if (refers.length === 0) {
    return (
      <EmptyState title="No services">
        {service.name} refers to no other service in its env, and the template lists none in depends_on.
      </EmptyState>
    )
  }

  return (
    <UsersTable
      workspace={workspace}
      users={refers.map((r) => ({
        name: r.service,
        service: workspace.services.find((s) => s.name === r.service),
        remote: workspace.external?.find((x) => x.name === r.service),
        use: { resource: r.service, vars: r.vars },
        order: r.dependsOn === true ? `starts before ${service.name}` : undefined,
      }))}
    />
  )
}

/**
 * ServiceUsedByTab, Referred by, is the other side of RefersToTab: the services of the workspace that refer to a service, and the
 * services of other workspaces that reach it through an external part.
 */
export function ServiceUsedByTab({ workspace, name }: { workspace: c.Workspace; name: string }) {
  const users = workspace.services.flatMap((s) => {
    const r = s.refers?.find((x) => x.service === name)

    return r
      ? [
          {
            name: s.name,
            service: s,
            use: { resource: name, vars: r.vars },
            order: r.dependsOn === true ? `starts after ${name}` : undefined,
          },
        ]
      : []
  })

  const external = workspace.services.find((s) => s.name === name)?.users ?? []

  if (users.length === 0 && external.length === 0) {
    return (
      <EmptyState title="No services">
        No other service refers to {name} in its env or lists it in depends_on, and no workspace reaches it.
      </EmptyState>
    )
  }

  return (
    <>
      {users.length > 0 && <UsersTable workspace={workspace} users={users} />}
      {external.length > 0 && <ExternalUsersTable users={external} />}
    </>
  )
}

/** ResourceUsedByTab is the other side of UsesTab: the services that reach a resource, through what, and how each is doing. */
export function ResourceUsedByTab({ workspace, name }: { workspace: c.Workspace; name: string }) {
  const users = workspace.services.flatMap((s) => {
    const use = s.uses?.find((u) => u.resource === name)

    return use ? [{ name: s.name, service: s, use }] : []
  })

  if (users.length === 0) {
    return <EmptyState title="No services">No service refers to {name} in its env or mounts it.</EmptyState>
  }

  return <UsersTable workspace={workspace} users={users} />
}

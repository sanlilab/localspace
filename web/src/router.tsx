import { createRootRoute, createRoute, createRouter, redirect } from "@tanstack/react-router"
import { z } from "zod"

import { Layout } from "@/components/layout"
import { FlowPage } from "@/pages/flow"
import { NewWorkspacePage } from "@/pages/new-workspace"
import { SecretsPage } from "@/pages/secrets"
import { TemplatePage } from "@/pages/template"
import { TemplatesPage } from "@/pages/templates"
import { WorkspacePage } from "@/pages/workspace"
import { UnitPage } from "@/pages/unit"
import { WorkspacesPage } from "@/pages/workspaces"
import { SettingsPage } from "@/pages/settings"

const root = createRootRoute({ component: Layout })

const routes = [
  createRoute({
    getParentRoute: () => root,
    path: "/",
    component: WorkspacesPage,
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/flow",
    component: FlowPage,
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/workspaces/$name",
    component: WorkspacePage,
    validateSearch: z.object({
      tab: z.string().optional(),
      unit: z.string().optional(),
    }),
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/workspaces/$name/units/$unit",
    component: UnitPage,
    validateSearch: z.object({ tab: z.string().optional() }),
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/new",
    component: NewWorkspacePage,
    validateSearch: z.object({ template: z.string().optional() }),
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/templates",
    component: TemplatesPage,
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/templates/$name",
    component: TemplatePage,
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/secrets",
    component: SecretsPage,
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/settings",
    beforeLoad: () => {
      // The settings live in sections, each its own path; the bare page opens the first.
      // oxlint-disable-next-line typescript/only-throw-error -- TanStack Router redirects by throwing its redirect.
      throw redirect({ to: "/settings/$section", params: { section: "public-urls" } })
    },
  }),
  createRoute({
    getParentRoute: () => root,
    path: "/settings/$section",
    component: SettingsPage,
  }),
]

export const router = createRouter({
  routeTree: root.addChildren(routes),
  defaultPreload: "intent",
})

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
}

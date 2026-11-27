import { createRootRoute, createRoute, createRouter } from "@tanstack/react-router"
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
import { SettingsPage, sections } from "@/pages/settings"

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
    component: SettingsPage,
    validateSearch: z.object({ section: z.enum(sections).optional() }),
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

// @ts-check
import { satteri } from "@astrojs/markdown-satteri"
import starlight from "@astrojs/starlight"
import { defineConfig } from "astro/config"
import starlightLinksValidator from "starlight-links-validator"

import { mermaid } from "./src/plugins/mermaid.ts"

// The site is served from GitHub Pages at https://sanlilab.github.io/localspace/. Links between pages start with
// the base, /localspace/, and starlight-links-validator fails the build when one points nowhere.
export default defineConfig({
  site: "https://sanlilab.github.io",
  base: "/localspace",
  trailingSlash: "always",
  markdown: {
    processor: satteri({ mdastPlugins: [mermaid] }),
  },
  integrations: [
    starlight({
      title: "localspace",
      description: "Run isolated copies of a system that spans several repositories, side by side on one machine.",
      // Copies of assets/logo-on-*.svg without their animation, which would play again on each page.
      logo: {
        light: "./src/assets/logo-on-light.svg",
        dark: "./src/assets/logo-on-dark.svg",
        replacesTitle: true,
      },
      favicon: "/favicon.svg",
      social: [{ icon: "github", label: "GitHub", href: "https://github.com/sanlilab/localspace" }],
      editLink: { baseUrl: "https://github.com/sanlilab/localspace/edit/main/docs/" },
      lastUpdated: true,
      customCss: [
        "@fontsource-variable/geist",
        "@fontsource-variable/geist-mono",
        "./src/styles/theme.css",
        "./src/styles/pele.css",
      ],
      plugins: [starlightLinksValidator()],
      // Each group answers one question about one part of the product. The labels are short nouns, and the pages keep
      // their URLs, so a page can sit in a group that its folder does not name.
      sidebar: [
        {
          label: "Get started",
          items: [
            { label: "Introduction", slug: "start/introduction" },
            { label: "Install", slug: "start/install" },
            { label: "Your first workspace", slug: "start/first-workspace" },
            { label: "One repository", slug: "start/one-repository" },
          ],
        },
        {
          label: "Coding agents",
          items: [
            { label: "Agent setup", slug: "guides/coding-agents" },
            { label: "MCP tools", slug: "reference/mcp" },
          ],
        },
        {
          label: "Templates",
          items: [
            { label: "Write a template", slug: "guides/templates" },
            { label: "Databases and resources", slug: "guides/resources" },
            { label: "Secrets", slug: "guides/secrets" },
            { label: "Examples", slug: "guides/template-examples" },
          ],
        },
        {
          label: "Workspaces",
          items: [
            { label: "Workspace lifecycle", slug: "concepts/how-it-works" },
            { label: "Branches", slug: "guides/branches" },
            { label: "Profiles", slug: "guides/profiles" },
            { label: "Logs and debugging", slug: "guides/debug" },
            { label: "What gets removed", slug: "concepts/safety" },
          ],
        },
        {
          label: "Networking",
          items: [
            { label: "URLs and HTTPS", slug: "guides/public-urls" },
            { label: "Fixed ports", slug: "guides/fixed-ports" },
          ],
        },
        {
          label: "Where services run",
          items: [
            {
              label: "Engines",
              collapsed: true,
              items: [
                { label: "Overview", slug: "guides/engines" },
                { label: "Process", slug: "guides/engines/native" },
                { label: "Docker", slug: "guides/engines/docker" },
                { label: "pm2", slug: "guides/engines/pm2" },
              ],
            },
            { label: "Shared services", slug: "guides/shared-services" },
            { label: "Remote services", slug: "guides/remote-services" },
            { label: "Services in other workspaces", slug: "guides/linked-workspaces" },
          ],
        },
        {
          label: "Dashboard",
          items: [
            { label: "Overview", slug: "guides/dashboard" },
            { label: "Remote access", slug: "guides/remote-dashboard" },
          ],
        },
        {
          label: "Reference",
          collapsed: true,
          items: [
            { label: "Template file", slug: "reference/template" },
            { label: "${...} references", slug: "reference/references" },
            { label: "Machine settings", slug: "reference/config" },
            { label: "Files and environment", slug: "reference/files" },
            { label: "Errors", slug: "reference/errors" },
            { label: "Glossary", slug: "concepts/glossary" },
            { label: "Commands", collapsed: true, items: [{ autogenerate: { directory: "reference/cli" } }] },
          ],
        },
        {
          label: "Extend and contribute",
          collapsed: true,
          items: [
            { label: "Write a plugin", slug: "plugins/write" },
            { label: "Architecture", slug: "concepts/architecture" },
            { label: "Develop localspace", slug: "contribute/develop" },
            { label: "Write documentation", slug: "contribute/write-docs" },
          ],
        },
      ],
    }),
  ],
})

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
      sidebar: [
        {
          label: "Get started",
          items: ["start/introduction", "start/install", "start/first-workspace", "start/one-repository"],
        },
        {
          label: "Guides",
          items: [
            "guides/templates",
            "guides/template-examples",
            "guides/branches",
            "guides/resources",
            "guides/public-urls",
            "guides/fixed-ports",
            "guides/shared-services",
            "guides/remote-services",
            "guides/linked-workspaces",
            "guides/secrets",
            "guides/debug",
            "guides/dashboard",
            "guides/remote-dashboard",
            "guides/coding-agents",
            "guides/engines",
          ],
        },
        {
          label: "Concepts",
          items: ["concepts/how-it-works", "concepts/safety", "concepts/architecture", "concepts/glossary"],
        },
        {
          label: "Reference",
          items: [
            "reference/template",
            "reference/references",
            "reference/config",
            "reference/files",
            "reference/errors",
            "reference/mcp",
            { label: "Commands", collapsed: true, items: [{ autogenerate: { directory: "reference/cli" } }] },
          ],
        },
        { label: "Plugins", items: ["plugins/write"] },
        { label: "Contribute", items: ["contribute/develop", "contribute/write-docs"] },
      ],
    }),
  ],
})

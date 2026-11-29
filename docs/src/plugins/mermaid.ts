import { render } from "pele"
import { defineMdastPlugin } from "satteri"

// mermaid renders each ```mermaid code block to an SVG at build time with Pele: no script on the page, and the
// colors come from the theme's CSS variables (src/styles/pele.css), so one SVG serves light and dark mode.
export function mermaid() {
  // Unique SVG IDs on a page with more than one diagram.
  let count = 0

  return defineMdastPlugin({
    name: "mermaid",
    code(node) {
      if (node.lang !== "mermaid") return

      const { svg } = render(node.value, { idPrefix: `pele-${count++}` })

      return { type: "html", value: svg }
    },
  })
}

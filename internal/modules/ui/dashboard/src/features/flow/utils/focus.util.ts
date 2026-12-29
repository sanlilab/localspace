import type { Edge, Node } from "@xyflow/react"

import { isTitle } from "@/features/flow/utils/layout"

/** Drawing is what the page draws. */
interface Drawing {
  nodes: Node[]
  edges: Edge[]
}

const faded = { opacity: 0.25 }
const fade = { transition: "opacity 150ms" }

/**
 * focused is drawing with only the card called id, what it links to and those links clear, and the rest faded. The
 * frames around a clear card stay clear too. Without a card of that name all of it is clear.
 */
export function focused({ nodes, edges }: Drawing, id: string | undefined): Drawing {
  const all = !nodes.some((n) => n.id === id)
  const touches = (e: Edge) => e.source === id || e.target === id
  const clear = new Set([id, ...edges.flatMap((e) => (touches(e) ? [e.source, e.target] : []))])

  // A frame comes before what it holds, so going backwards marks the inner ones first.
  for (const n of nodes.toReversed()) {
    if (clear.has(n.id)) {
      clear.add(n.parentId)
    }
  }

  const isClear = (n: Node) => all || clear.has(isTitle(n) ? n.parentId : n.id)

  return {
    nodes: nodes.map((n) => ({
      ...n,
      selected: n.id === id,
      style: { ...n.style, ...fade, ...(isClear(n) ? {} : faded) },
    })),
    edges: edges.map((e) => ({
      ...e,
      zIndex: !all && touches(e) ? 1 : 0,
      data: { ...e.data, faded: !all && !touches(e), strong: !all && touches(e) },
    })),
  }
}

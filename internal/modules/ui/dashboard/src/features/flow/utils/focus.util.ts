import type { Edge, Node } from "@xyflow/react"

import { isTitle, isUnit } from "@/features/flow/utils/layout"
import { placeOf } from "@/features/flow/utils/outside.util"

/** Drawing is what the page draws. */
interface Drawing {
  nodes: Node[]
  edges: Edge[]
}

const faded = { opacity: 0.25 }
const fade = { transition: "opacity 150ms" }

/**
 * focused is drawing with only the card called id, what it links to and those links clear, and the rest faded. The
 * frames around a clear card stay clear too. A card of something elsewhere stands for its address, so the cards of other
 * workspaces with the same address count as picked with it. Without a card of that name all of it is clear.
 */
export function focused({ nodes, edges }: Drawing, id: string | undefined): Drawing {
  const all = !nodes.some((n) => n.id === id)
  const picked = new Set([id, ...sameAddress(nodes, id)])
  const touches = (e: Edge) => picked.has(e.source) || picked.has(e.target)
  const clear = new Set([...picked, ...edges.flatMap((e) => (touches(e) ? [e.source, e.target] : []))])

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

/** sameAddress are the cards that reach the same address elsewhere as the card called id. */
function sameAddress(nodes: Node[], id: string | undefined): string[] {
  const elsewhere = nodes.filter((n) => isUnit(n)).filter((n) => placeOf(n.data.node))
  const url = elsewhere.find((n) => n.id === id)?.data.node.remote?.url

  return url === undefined ? [] : elsewhere.flatMap((n) => (n.data.node.remote?.url === url ? [n.id] : []))
}

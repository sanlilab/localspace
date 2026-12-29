import ELK, { type ElkNode } from "elkjs/lib/elk-api.js"
import workerURL from "elkjs/lib/elk-worker.min.js?url"

/** patience is how long a layout may take before the page gives up on it. */
const patience = 30_000

/**
 * place has ELK place root. It runs in a worker, so the page answers while ELK works, and an abort by signal ends the
 * worker: a layout that nobody waits for any more takes no time from the next.
 */
export async function place(root: ElkNode, signal: AbortSignal): Promise<ElkNode> {
  const elk = new ELK({ workerFactory: () => new Worker(workerURL) })
  const late = AbortSignal.timeout(patience)

  try {
    return await Promise.race([elk.layout(root), ended(signal), ended(late)])
  } catch (error) {
    throw late.aborted ? new Error(`The layout took longer than ${String(patience / 1000)} seconds.`) : error
  } finally {
    elk.terminateWorker()
  }
}

/** ended rejects once signal aborts. */
function ended(signal: AbortSignal): Promise<never> {
  return new Promise((_, reject) => {
    signal.addEventListener("abort", () => {
      reject(new Error("aborted"))
    })
  })
}

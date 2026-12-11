import { z } from "zod"

// The page's Content-Security-Policy forbids eval, which zod probes for to compile its schemas. main.tsx imports this
// module first, so the setting holds before any other module defines or parses a schema.
z.config({ jitless: true })

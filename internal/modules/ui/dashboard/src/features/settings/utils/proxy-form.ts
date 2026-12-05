import { z } from "zod"

/** The domains offered at a click; any other DNS label can be typed. localhost alone needs no DNS server. */
export const domains = ["lo", "test", "localhost", "localspace"]
export const hosts = [
  { value: "{service}.{workspace}", label: "Service first" },
  { value: "{workspace}.{service}", label: "Workspace first" },
]

/** maxDomain is the longest domain that leaves room for a service and a workspace label of 63 characters. */
const maxDomain = 125

const port = z.number().int().min(1, "1 to 65535").max(65_535, "1 to 65535")
export const schema = z.object({
  provider: z.string(),
  // address and ip come from toggles of known values; the server checks them too.
  address: z.string(),
  domain: z
    .string()
    .transform((d) => d.trim().replace(/^\.+/u, "").toLowerCase())
    .pipe(
      z
        .string()
        .regex(
          /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$/u,
          "Lowercase labels with dots between them, such as lo or acme.lo"
        )
        .max(maxDomain, `At most ${String(maxDomain)} characters, so the longest host names fit in 253`)
    ),
  host: z.string(),
  https: z.boolean(),
  ip: z.string(),
  httpPort: port,
  httpsPort: port,
  dnsPort: port,
})

export type Form = z.input<typeof schema>

/** example is a public URL as the form's choices would make it, for a service booking of a workspace shop-a. */
export function example(p: Form, lanIp?: string) {
  if (p.address === "ip") {
    return `http://${p.ip === "lan" ? (lanIp ?? "192.168.1.20") : "127.0.0.1"}:20007`
  }

  const host = p.host.replace("{service}", "booking").replace("{workspace}", "shop-a")
  const domain = p.domain.trim().replace(/^\.+/u, "")

  const [scheme, listen, standard] = p.https ? ["https", p.httpsPort, 443] : ["http", p.httpPort, 80]

  return listen === standard ? `${scheme}://${host}.${domain}` : `${scheme}://${host}.${domain}:${String(listen)}`
}

/**
 * Part is the share of the proxy settings a settings section edits: naming (public URLs), the DNS server's port, or
 * HTTPS. Every part saves the whole proxy section of config.yaml, so a save never loses another section's values.
 */
export type Part = "urls" | "dns" | "https"

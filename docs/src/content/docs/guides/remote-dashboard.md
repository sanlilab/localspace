---
title: Reach the dashboard from a different machine
description: Open the dashboard of another computer through an SSH tunnel or a reverse proxy, and sign in with a single-use code.
---

`lo ui serve` listens on `127.0.0.1` only, so only the machine that runs it can open the dashboard. This guide shows two ways to open the dashboard from another computer: an SSH tunnel, or a reverse proxy such as Tailscale Serve, Caddy, or nginx.

:::caution
The dashboard gives full control of the machine. It opens a shell in each service, runs commands, installs plugins, and changes secrets. Anyone who can sign in to the dashboard can run commands as your user. Give access only to people who are allowed to have a shell on the machine.
:::

## SSH tunnel

An SSH tunnel needs no change in localspace. The browser on your computer connects to the dashboard as if the dashboard ran there.

1. On your computer, run:

   ```sh
   ssh -L 7090:127.0.0.1:7090 devbox
   ```

2. In that SSH session, run `lo ui code`. Copy the address that starts with `http://127.0.0.1:7090/`.
3. Open the address in the browser on your computer.

## Reverse proxy

A reverse proxy listens on the network, gives the dashboard a host name and HTTPS, and sends the requests to `127.0.0.1:7090`. The dashboard refuses a request with a host name that it does not know, so you must add the host name of the proxy to `ui.hosts`.

1. Start the reverse proxy. For examples, see the sections after this procedure.
2. Add the host name of the proxy to `config.yaml`:

   ```yaml title="~/.localspace/config.yaml"
   ui:
     hosts: [devbox.example.ts.net]
   ```

3. Stop `lo ui serve` and start it again, so that it reads the setting.
4. On the machine that runs localspace, run `lo ui code`. The command prints an address such as `https://devbox.example.ts.net/#code=<code>`.
5. Open the address in the browser of the other computer within 5 minutes. The code works once.

If the page shows `host <name> is not this dashboard`, the proxy sends another host name. Add that name to `ui.hosts`.

### Tailscale

Tailscale Serve makes the dashboard available over HTTPS, and only to the devices of your tailnet:

```sh
tailscale serve --bg 7090
```

The host name is the name of the machine in your tailnet, such as `devbox.example.ts.net`.

### Caddy

```text title="Caddyfile"
devbox.example.com {
  reverse_proxy 127.0.0.1:7090
}
```

Caddy sends the host name and the scheme to the dashboard. If the proxy is on a network that other people use, add authentication in Caddy, for example `basic_auth`.

### Nginx

```nginx
server {
  listen 443 ssl;
  server_name devbox.example.com;

  location / {
    proxy_pass http://127.0.0.1:7090;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
  }
}
```

The terminals of the dashboard need the `Upgrade` and `Connection` headers.

## Rules of the sign-in

These rules apply when you sign in:

- The token in `ui.token` signs in only on this machine. A request that comes through a reverse proxy cannot use it.
- `lo ui code` prints a code that works once and is valid for 5 minutes. Only `lo` on this machine can get a code.
- A session stays valid for 30 days after its last use.
- The browser keeps the session in the local storage of the dashboard's address, not in a cookie. The page sends it in a request header, never in the URL, so the logs of the proxy do not contain it.
- `lo ui sessions` lists the sessions. `lo ui sessions rm <id>` signs out one browser and closes its open terminals and log streams immediately. To sign in again, the browser needs a new code.
- `lo ui token rotate` replaces the token and signs out all browsers.

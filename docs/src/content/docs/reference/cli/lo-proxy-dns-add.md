---
title: lo proxy dns add
description: "Make localspace's DNS server answer the names that workspaces use in a domain."
sidebar:
  label: proxy dns add
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Add domains to the settings. The DNS server answers only the names that workspaces use in them, such as front.shop-a.acme.com, and sends each other name on. Run lo proxy dns setup one time after this, to send the domains to the server.

## Usage

```sh
lo proxy dns add <domain>...
```

## See also

- [lo proxy dns](/localspace/reference/cli/lo-proxy-dns/)

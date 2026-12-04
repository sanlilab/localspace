---
title: lo proxy dns
description: "Show if names in the domains reach this machine, and how to set that up."
sidebar:
  label: proxy dns
---

<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->

Show if names in the domains reach this machine, and how to set that up.

## Usage

```sh
lo proxy dns
```

## Commands

| Command | Description |
| --- | --- |
| [lo proxy dns add](/localspace/reference/cli/lo-proxy-dns-add/) | Make localspace's DNS server answer the names that workspaces use in a domain. |
| [lo proxy dns ls](/localspace/reference/cli/lo-proxy-dns-ls/) | List the domains that the DNS server answers, the template that has each domain, and the names it answers. |
| [lo proxy dns rm](/localspace/reference/cli/lo-proxy-dns-rm/) | Stop answering the names in a domain, and delete its resolver file with sudo and a password prompt. |
| [lo proxy dns setup](/localspace/reference/cli/lo-proxy-dns-setup/) | Send the domains' names to localspace's DNS server one time, with sudo and a password prompt. |

## See also

- [lo proxy](/localspace/reference/cli/lo-proxy/)

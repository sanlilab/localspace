---
title: Use services that run elsewhere
description: Use a service or a resource that runs on staging, on a test server, or at a third party, and select it for each workspace.
---

Some parts of a system do not run on your machine. A booking service can run on staging, a database can run on a test server, and a payment API can be the sandbox of a third party. A template lists such a part as a remote or as an external part. localspace never starts, stops, or removes it.

A template lists the remotes of a service or a resource. Each workspace then selects whether the service runs on your machine or on one of its remotes. The services that use it get the address and the attributes of that choice, through the same references.

## Remotes and external parts

A remote is a deployment of a service or a resource that runs somewhere other than this machine. A URL identifies it. The service or resource is in the template, so it can also run on your machine. It lists its remotes in its `remotes:` field, and each workspace selects the local copy or one remote.

```yaml
services:
  booking:
    port: 8080
    remotes:
      staging:
        url: https://booking.staging.acme.com
```

An external part is something that the services use, but that lives outside the workspace. It goes in the top-level `external:` field. The template has no service or resource for it, so it has no local copy. A part with one URL has nothing to select. A part with a list of sources lets each workspace select one source.

A source can also be a service of another workspace. See [connect workspaces of different templates](/localspace/guides/linked-workspaces/).

```yaml
external:
  stripe:
    url: https://api.stripe.com
```

| Term          | Where it goes in the template                     | Local copy | Selected for each workspace |
| ------------- | ------------------------------------------------- | ---------- | --------------------------- |
| Remote        | In `remotes:` of a service or of a resource       | Yes        | Yes                         |
| External part | In the top-level `external:`, next to `services:` | No         | Only with `from`            |

References read both in the same form. `${booking.internal_url}` reads the remote when the workspace selects it, and `${stripe.url}` reads the external part. For complete templates, see [template examples](/localspace/guides/template-examples/).

## List the remotes in the template

A service or a resource lists its remotes in `remotes`. Each remote has a `url`, and it can have a `ready` check and `attrs`.

```yaml title="localspace.yaml"
services:
  booking:
    repo: booking-service
    port: 8080
    attrs:
      api_key: dev-key
    remotes:
      staging:
        url: https://booking.staging.acme.com
        ready: /health
        attrs:
          api_key: ${secret:booking/staging_key}
  payment:
    repo: payment-service
    env:
      BOOKING_URL: ${booking.internal_url}
      BOOKING_API_KEY: ${booking.api_key}

resources:
  booking-db:
    kind: postgres
    remotes:
      staging:
        url: ${secret:booking-db/staging_url}

external:
  stripe:
    url: https://api.stripe.com
    attrs:
      key: ${secret:stripe/test_key}
```

| Field      | Meaning                                                                                                                                                                                                                                                                 |
| ---------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `url`      | Where the remote answers. It can contain `${secret:...}` and `${env:...}`.                                                                                                                                                                                              |
| `ready`    | A check that shows whether the remote answers. See [check a remote](#check-a-remote).                                                                                                                                                                                   |
| `attrs`    | The attributes that references read from the remote, in addition to those that its URL provides.                                                                                                                                                                        |
| `default`  | On a service or a resource: the remote that a workspace uses when it selects nothing.                                                                                                                                                                                   |
| `external` | At the top level: the parts that the services use and that live outside the workspace, with no service or resource in the template. An external part is a remote, such as the sandbox of a third party. It can also reach a service of a workspace of another template. |

A URL such as `url: ${env:BOOKING_STAGING_URL}` keeps the address out of the template. Each developer sets the variable on their own machine.

### The values that a remote gives

The URL of a remote provides the built-in attributes. For a service, they are these:

- `internal_url`, `public_url`, and `url` are the URL.
- `host` and `internal_host` are its host.
- `port` and `public_port` are its port. A URL without a port gives the port of its scheme, such as 443 for `https`.

A remote of a resource gets `url`, `host`, `port`, and `name` from its URL. `name` is the path of the URL, for example `booking` for `postgres://db.acme.com/booking`. A remote provides the other attributes of the resource kind only through `attrs`.

The `attrs` of a service are extra attributes that have a value when the service runs on your machine. Each remote of the service must provide every one of them. A service that reads `${booking.api_key}` then works with any choice.

## Select where a service runs

Use the same pairs as for [branches](/localspace/guides/branches/). The value is `remote:<name>` or a URL.

```sh
lo new shop-a --template shopping
lo new shop-b --template shopping booking=remote:staging
lo new shop-c --template shopping booking=https://booking.qa.acme.com \
  --attr booking.api_key='${secret:booking/qa_key}'
```

| Pair                         | Meaning                                                                                           |
| ---------------------------- | ------------------------------------------------------------------------------------------------- |
| `booking=remote:staging`     | The remote `staging` that the template lists.                                                     |
| `booking=https://...`        | A URL that you enter. The template does not list it.                                              |
| `booking-db='${secret:...}'` | A URL in a secret. It stays out of the shell history and the state, and it is shown masked.       |
| `booking=local`              | The service runs on your machine at the default ref, even when the template has a default remote. |
| `booking=develop`            | The service runs on your machine from the branch `develop`.                                       |

A value with a scheme, such as `https://` or `postgres://`, contains `:`. Git refuses `:` in a branch name, and a path starts with `/`, `~/`, or `.`. A value is therefore always exactly one of a remote, a branch, or a path.

A resource takes the same values: `booking-db=remote:staging`, a URL, or `booking-db=local`. A volume has no remote.

### The default remote

`default: staging` makes `staging` the remote of every workspace that selects nothing. To run the service on your machine, use `booking=local`, a branch for the service, `--service booking`, or `--own booking`. A pair for the repository, such as `booking-service=develop`, does not change the choice of the services of that repository that use a remote.

### Attributes for a workspace

To give an attribute to the remote of a service or a resource in one workspace, use `--attr <unit>.<attribute>=<value>`, where `<unit>` is the name of the service or resource. The value replaces the one in the template, and it can be `${secret:...}`. This is how a URL that you enter gets the attributes that the local service has.

`lo new` refuses a remote that does not provide an attribute that a service reads, and the error names the attribute. In the example above, a URL with no `--attr booking.api_key=...` fails with a message about `api_key`.

You cannot use `--share` for a service that runs on a remote. `lo new` refuses it. A shared service also cannot use a service or a resource that runs on a remote.

## Check a remote

`ready` has the same two forms as the `ready` of a service:

- A string that starts with `/` is a path. localspace sends an HTTP GET request to the URL with that path. The remote answers when the status code is lower than 400.
- Any other string is a shell command that runs on your machine. The remote answers when the exit code is 0.

localspace runs the check at `lo up`, and each time a page or `lo ls` reads the status. The status of a remote is `reachable` or `unreachable`. A remote without `ready` has the status `remote`, because nothing shows whether it answers.

A service that lists a remote in `depends_on` waits for the `ready` check of that remote. The wait ends when the remote answers, or after 15 seconds. If the remote does not answer, the service does not start, and `lo up` shows it as failed, with the reason.

## How localspace treats a remote

| Command               | Effect on a remote                                                                          |
| --------------------- | ------------------------------------------------------------------------------------------- |
| `lo up`, `lo restart` | Nothing starts. `lo up --service payment` does not start a remote that the workspace has.   |
| `lo down`             | Nothing stops.                                                                              |
| `lo rm`               | It does nothing to the remote.                                                              |
| `lo ls`, `lo graph`   | They show it as `booking@remote:staging`, or with the URL that you entered, and its status. |
| `lo env`              | It shows the variables with the values of the remote. A secret shows as `********`.         |

A remote has no worktree, no port, no logs, no usage, and no unit, which is the process or container that localspace runs for a service or a resource. A command that uses the process of the service, such as `lo exec` or `lo env`, tells you that the service runs on a remote.

## Move a service between your machine and a remote

Use `lo set`.

```sh
lo set shop-b booking=develop
lo set shop-a booking=https://booking.qa.acme.com
lo set shop-c --attr booking.api_key='${secret:booking/other_key}'
```

When a service moves from your machine to a remote, localspace stops it and removes its container. It keeps the worktree and the data of its resources, and uses them again when the service moves back.

The services that read the moved service or resource restart with the new values. If the workspace is up, a service that moves back to your machine starts. If the workspace is down, it starts at the next `lo up`.

A new choice replaces the attributes that you gave for the previous one. `lo set` refuses a remote that does not provide an attribute that a service reads, with the same error as `lo new`.

## Select in the dashboard

The dashboard offers the same choices. The form for a new workspace has a list for each resource, and for each service that has remotes in the template. The list contains `Local`, each remote of the template, and `Remote URL`. The default remote of the template is selected at the start. A service without remotes in the template runs locally. To give it a URL later, use `lo set`.

When you select a remote, the form shows the attributes of the service or resource with the values of the remote. A mark shows an attribute that the remote does not provide. A value that you type replaces the value of the remote.

To move a service or a resource of a workspace, use `Where it runs` on its page. The button appears when the template lists remotes for the service or resource, or when it already runs elsewhere. For any other service or resource, use `lo set`. The `Switch` button of a repository has the same lists for the services of that repository.

A remote has a cloud icon in the tables, on the flow page, and on the page of the remote. A row shows the name of the remote, or the host of a URL that you entered, along with the URL and the status. A remote has no logs, no terminal, and no usage.

## Related

- [Template file](/localspace/reference/template/#remotes) lists the fields.
- [References](/localspace/reference/references/#remote-attributes) explains the value that a reference reads from a remote.
- [Connect workspaces of different templates](/localspace/guides/linked-workspaces/) explains how an external part reaches a service of another workspace.
- [Select branches](/localspace/guides/branches/) explains the forms of a pair.
- [Secrets](/localspace/guides/secrets/) explains how to store the values that a remote uses.

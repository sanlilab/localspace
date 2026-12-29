---
title: Store secrets
description: Keep API keys and passwords out of a template, store them on your machine, and use them in the environment of a service.
---

A template is a file that you can share and commit, so a secret such as an API key must not be in it. Instead, the template holds a reference to the secret. When localspace starts the service, it reads the value from a secret store.

## Use a secret in a template

1. Write a reference in the `env` of a service. The form is `${secret:path}`, where the path is a name that you choose, for example `stripe/key`.

   ```yaml title="localspace.yaml"
   services:
     orders:
       repo: orders-api
       port: 8080
       env:
         STRIPE_KEY: ${secret:stripe/key}
   ```

2. Store the value. `lo secret set` reads the value from standard input:

   ```sh
   printf '%s' "sk_test_123" | lo secret set stripe/key
   ```

   To read the value from a file, use `lo secret set stripe/key < key.txt`. localspace removes one trailing newline from the value.

3. Start the workspace:

   ```sh
   lo up shop-a
   ```

   The service gets the real value in `STRIPE_KEY`.

A path must be relative, such as `stripe/key`. It cannot start with `/`, and it cannot leave the store with `..`. A value cannot be empty.

:::note
`lo template validate` checks only that a reference has a path. It does not look in the store.
:::

If a secret is not in the store, `lo up` fails with the error `not_found`. The message shows the `lo secret set` command to run.

## Store and list secrets

`lo secret set <path>` stores a value. If the path already has a value, the command replaces it.

`lo secret ls` lists the stored paths. It never shows a value.

```sh
lo secret ls
```

The **Secrets** page of the dashboard does the same. It lists the paths, and you can type a path and a value to store a secret. The dashboard sends the value to `lo ui serve` once and does not show it again.

## The file store

The default store is a directory of files. Each secret is one file in the `secrets` directory of the localspace home, for example `~/.localspace/secrets/stripe/key`. The path of the secret is the path of the file.

- localspace creates the directories with mode `0700` and the files with mode `0600`. Only your user can read them.
- `lo doctor` reports a `secrets` directory that has a different mode. To correct the mode, run `chmod 700` on the directory.
- The files are not encrypted. Do not copy the directory to a place that other users can read.

## Find the missing secrets

To see which secrets a template needs and which ones are not in the store, run `lo secret check`:

```sh
lo secret check --template shop --service booking
```

```text
SECRET          SERVICES  STATUS
maps/key        booking   ok
stripe/key      payment   missing
stripe/webhook  payment   missing
```

- Without `--service`, the command checks all the services of the template. With `--service`, it also checks the services that the selected ones need. To leave those out, add `--no-deps`.
- A service on a remote needs other secrets than one that runs on your machine. To check the secrets for a remote, name it as you do for `lo new`, for example `payment=remote:staging`.
- Without `--template`, the command checks the `.localspace.yaml` of the repository that you are in.

The status is `unknown` if the store fails. The command exits with 0 only if the store has every secret, so you can use it in a script. The output never shows a value.

To check everything else that a workspace needs too, such as programs and repositories, use `lo new --dry-run`. See [Check a template before you use it](/localspace/guides/templates/#check-a-template-before-you-use-it).

A running service keeps the value of a secret that it started with. After you change a secret, run `lo restart <workspace> --changed` to restart the services that read it. See [Restart only what changed](/localspace/guides/debug/#restart-only-what-changed).

## Masked values

localspace masks secrets in its output. A variable is secret if its value in the template contains a `${secret:...}` reference.

```sh
lo env shop-a orders
```

The command shows `STRIPE_KEY=********`. To show the real values, add `--reveal`:

```sh
lo env shop-a orders --reveal
```

The `env` tool of the MCP server always masks secret values. The dashboard masks them until you select **Reveal secrets**.

:::caution
Use `--reveal` only in a terminal that nobody else sees. The value that it prints can stay in your shell history or in a log.
:::

Masking applies only to the output of localspace. The service itself gets the real value in its environment.

## Use a different secret store

The `secrets:` machine setting names the store. The default is `file`.

```yaml title="~/.localspace/config.yaml"
secrets: env
```

A plugin can add a store. For example, the example plugin `envsecret` in the `sdk` module reads the values from environment variables. To use a plugin store, install the plugin, then set `secrets:` to the name of its store. See [Write a plugin](/localspace/plugins/write/).

A plugin store can be read-only, in which case `lo secret set` fails.

`lo secret set`, `lo secret ls`, and every `${secret:path}` reference use the store that `secrets:` names. When you select another store, localspace does not read the file store.

## Related

- [Write a template](/localspace/guides/templates/) shows the other references in `env`.
- [References](/localspace/reference/references/) lists each `${...}` form.
- [`lo secret set`](/localspace/reference/cli/lo-secret-set/), [`lo secret ls`](/localspace/reference/cli/lo-secret-ls/), [`lo secret check`](/localspace/reference/cli/lo-secret-check/), and [`lo env`](/localspace/reference/cli/lo-env/) list all the flags.
- [Machine settings](/localspace/reference/config/) describes the `secrets:` setting.

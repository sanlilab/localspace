---
title: Engines
description: What an engine is, which engine runs each service, and how to select the engines for your machine.
---

An engine is the part of localspace that starts, stops, and watches the services of a workspace. localspace has two built-in engines, and a plugin can add more.

| Engine                                        | Runs                            | Comes with localspace |
| --------------------------------------------- | ------------------------------- | --------------------- |
| [Process](/localspace/guides/engines/native/) | Services that run as processes  | Yes, as `native`      |
| [Docker](/localspace/guides/engines/docker/)  | Services that run as containers | Yes, as `docker`      |
| [pm2](/localspace/guides/engines/pm2/)        | Services that run as processes  | No, it is a plugin    |

## Which engine runs a service

Each service runs in one of two ways. This is the run kind of the service.

| Run kind         | Meaning                                        | Default engine |
| ---------------- | ---------------------------------------------- | -------------- |
| `run: container` | The service runs in a container.               | `docker`       |
| `run: process`   | The service runs as a process on your machine. | `native`       |

The template can set `run:` on a service. If it does not, localspace looks at the source of the service:

- A source with a Dockerfile runs as a container.
- Any other source runs as a process. localspace uses the command that it finds, or the `command` of the template.
- A service with an `image` always runs as a container.

The resources of a workspace, such as Postgres and Redis, always run as containers.

## Select the engines

The template does not select an engine. You select the engines for your machine in the machine settings. Both keys are optional.

```yaml title="~/.localspace/config.yaml"
engines:
  container: docker
  process: native
```

The value is the name of an installed engine, and the engine must support the run kind of its key. If the name is wrong, localspace refuses to create a workspace and lists the installed engines.

## Existing workspaces keep their engines

A workspace keeps the engines that were set when you created it. This is called the pin, and it includes the Docker context.

If you change `engines:` or switch the Docker context, existing workspaces continue to use their pinned engine and context. Only new workspaces use the new settings.

## Check the engines

Run `lo doctor`. Each engine reports its own check. To see the CPU and the memory that each engine uses, run `lo stats`.

## Related

- [Machine settings](/localspace/reference/config/)
- [Logs and debugging](/localspace/guides/debug/)
- [Write a plugin](/localspace/plugins/write/), to add an engine of your own

---
title: Run one repository
description: Run a repository from a git worktree with a .localspace.yaml file, without a template, in a workspace named after the branch.
---

Sometimes a system has only one repository, or you want to run only the code that you changed. In that case, you do not need a template. You put a `.localspace.yaml` file in the repository instead. This is called worktree mode.

In worktree mode, `lo up` runs the checkout that you are in, as it is, and names the workspace after the branch. Coding agents use this mode: an agent works in a git worktree and runs `lo up` there.

## Write the file

Put `.localspace.yaml` at the root of the repository. The file has the same fields as a template, with two differences: it has no `repos` field, and a service has no `repo` field. Each service runs from the checkout that contains the file.

```yaml title=".localspace.yaml"
services:
  api:
    port: 8080
    env:
      DATABASE_URL: ${db.url}

resources:
  db:
    kind: postgres
```

Commit the file, so that every worktree of the repository has it. If the file has a `repos` field or a `repo` field, `lo up` shows an error.

## Start a workspace

1. Go to a git worktree of the repository. To create a worktree for a new branch, run these commands:

   ```sh
   git worktree add ../api-feature-x -b feature/x
   cd ../api-feature-x
   ```

2. Run `lo up` without a workspace name:

   ```sh
   lo up
   ```

   `lo up` reads `.localspace.yaml`, saves the workspace, and starts it. The workspace is named after the branch, with each `/` replaced by `-`. For example, the branch `feature/x` gives the workspace `feature-x`.

3. List the workspaces:

   ```sh
   lo ls
   ```

   In the line for `feature-x`, the template column shows the name of the repository.

To stop the workspace, run `lo down` in the same worktree. To start it again, run `lo up`. Both commands find the workspace from the branch of the checkout.

## What localspace changes

Worktree mode leaves your checkout alone:

- Each service runs from your worktree. localspace does not create a worktree, and it does not move your files.
- localspace did not create the worktree, so it never removes it. `lo rm feature-x` removes the workspace, its resources, and its data, but not your worktree.
- You can run `lo up` in a subdirectory of the worktree. localspace finds the root of the checkout.
- Each workspace has its own ports, databases, environment variables, and public URLs, as a workspace from a template does.

## Errors

| Situation                                                                                       | Result                                                                                                                                                                       |
| ----------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The checkout has no `.localspace.yaml` file, or it is not in a git repository                   | `lo up` tells you to name a workspace, or to run the command in a worktree of a repository that has `.localspace.yaml`.                                                      |
| The checkout is on a detached HEAD                                                              | `lo up` refuses. Check out a branch, because the workspace takes its name from the branch.                                                                                   |
| A workspace with the same name belongs to another checkout                                      | `lo up` names the workspace `<repo>--<branch>`. If that name is taken too, `lo up` refuses with a `conflict` error. Rename the branch or remove one of the other workspaces. |
| A shared instance has the name, or a log or worktree directory of the name is still on the disk | `lo up` refuses with a `conflict` error. See [directory names](/localspace/reference/files/#directory-names).                                                                |
| The branch name has characters that a workspace name cannot have                                | `lo up` refuses with an `invalid` error. A name can contain letters, digits, `.`, `_`, and `-`, and it starts with a letter or a digit.                                      |

## Use worktree mode from an agent

The `up` MCP tool of `lo mcp` has a `dir` argument that does the same thing. Give it a directory in the worktree of the repository, and it creates and starts the workspace of the branch. See the guide for [coding agents](/localspace/guides/coding-agents/).

## Next steps

- Read the [templates](/localspace/guides/templates/) guide for all the fields of the file.
- Read the [glossary](/localspace/concepts/glossary/) for the difference between worktree mode and template mode.

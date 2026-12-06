---
title: Write documentation
description: The writing rules of the localspace documentation, how the pages are grouped, and how to check and preview your text.
---

The localspace documentation follows the [Google developer documentation style guide](https://developers.google.com/style). The goal is text that a tired developer understands on the first read, including a developer whose first language is not English.

This page lists the rules that matter most here. When this page does not cover a question, follow the Google guide.

## Check your text

Vale checks the text against two sets of rules in `docs/vale/styles`. `Google` is the Vale package of the Google guide. `Docs` holds the rules of this project. The file `.vale.ini` lists the Google rules that are turned off, with the reason for each. The commit hook and CI run the same check.

1. Install Vale: `brew install vale`.
2. From the root of the repository, run the check:

   ```sh
   make docs-lint
   ```

3. Fix each error. Vale shows the rule and what to write instead.

Vale checks only mechanical rules, such as contractions, semicolons, heading case, first-person pronouns, and a list of words. It warns about sentences longer than 35 words, but a warning does not fail the check. Vale cannot tell whether a sentence is clear, so read your text again with the rules on this page.

If Vale reports an error on text that you cannot change, such as a quotation, turn the rule off around it:

```md
<!-- vale Docs.Words = NO -->

Text that you cannot change.

<!-- vale Docs.Words = YES -->
```

## Where a page goes

The sidebar groups pages by the part of the product that they are about, not by the type of page. Each group answers one question.

| Group                 | The question it answers                          |
| --------------------- | ------------------------------------------------ |
| Get started           | How do I begin?                                  |
| Coding agents         | How does my coding agent use localspace?         |
| Templates             | How do I describe my system?                     |
| Workspaces            | How do I run and manage one copy of my system?   |
| Networking            | How do I reach a workspace?                      |
| Where services run    | Where does each service run, and what runs it?   |
| Dashboard             | How do I see everything in one place?            |
| Reference             | What is the exact field, setting, code, or flag? |
| Extend and contribute | How do I change localspace itself?               |

Put a new page in the group whose question it answers. The sidebar is defined in `docs/astro.config.mjs`. A sidebar label is a short noun phrase, such as "Branches", and it can be shorter than the title of the page.

## Page types

Each page has one type. Do not mix types on one page.

| Type        | The page shows the reader               | Example                  |
| ----------- | --------------------------------------- | ------------------------ |
| Tutorial    | How to get a first result, step by step | Run your first workspace |
| How-to      | How to do one task                      | Select branches          |
| Explanation | How localspace works, and why           | How it works             |
| Reference   | Every fact about one thing, in tables   | Template file            |

A how-to page can link to an explanation page for the reason, and to a reference page for all the options. In a tutorial, tell the reader what they see after each step.

## Words

<!-- vale Docs.Words = NO -->

Use the short, everyday word. Write "use", not "utilize". Write "to", not "in order to".

- Talk to the reader as "you".
- Do not write "simply", "easily", "just", or "please" in instructions. If the task were simple, the reader would not be on the page.
- Write "for example" and "that is", not "e.g." and "i.e.". Do not end a list with "etc.". Say that the list is partial, or give the full list.
- Do not use idioms or metaphors. They are hard to translate.

<!-- vale Docs.Words = YES -->

### One term for one thing

Use the same term for the same thing on all pages. The [glossary](/localspace/concepts/glossary/) lists the terms. For example, always write "workspace" for a workspace. On an introductory page, you can explain a workspace as a copy of your system, but then keep the term.

Some terms are internal, such as "unit", "source", and "engine". On a page for users, explain the term the first time it appears, or use a plainer word.

- Write `lo` for the command and localspace for the product.
- Write the names of commands, flags, files, fields, and values as code: `lo up`, `--json`, `localspace.yaml`.
- Write the labels of the dashboard in bold: **Settings**.

## Sentences

- Write one thought in a sentence. In a procedure, write one instruction in a sentence.
- Keep most sentences under 25 words. Mix short and long sentences. A page of only short sentences reads like a list of commands.
- Use the active voice and say who does what: "`lo up` starts the services", not "the services are started".
- Use the present tense. Use "will" only for something that happens later.
- Do not use contractions. Write "do not" and "it is" in full.
- Keep words such as "the", "a", and "that". "Remove the backup file" has one meaning. "Remove backup file" has two.
- Make each "it" and "this" point to one clear thing. If in doubt, repeat the noun.

## Procedures

Write the steps of a task as a numbered list.

1. Start each step with a verb in the imperative: "Run `lo up`."
2. Put the condition before the instruction: "If the port is busy, stop the other program." The reader can then skip a step that does not apply.
3. Put the result of a step after the step, in a separate sentence.

To introduce a single command, put the goal first: "To update `lo`, run `lo self-update`."

## Paragraphs and lists

- Give each paragraph one topic, and start with the sentence that states it.
- Give the general fact first, then the details. Give the common case first, then the exceptions.
- Use a numbered list for a sequence and a bulleted list for everything else. Introduce a list with a complete sentence that ends with a colon.
- Use a table for parallel facts, such as an option with its meaning and its default.

## Punctuation

- Do not use semicolons. Write two sentences.
- Do not use dashes to join clauses. Write two sentences, or use a comma.
- Use the serial comma: "ports, databases, and URLs".
- Write headings in sentence case: "Use a database", not "Use A Database".

A heading of a task starts with a verb: "Install the engine". A heading of a concept is a noun phrase: "Template example". Other pages link to headings, so check the links before you rename one.

## Notes and cautions

A note gives extra information. Do not put a required step in a note.

```md
:::note
`lo down` keeps the worktrees and the data.
:::
```

A caution warns the reader about a risk of data loss. Start with the instruction, then give the result.

```md
:::caution
Do not run `lo rm --force` on a workspace with work that you did not push. The command deletes that work.
:::
```

## Format

- Give each code block a language, and a title when it shows a file:

  ````md
  ```yaml title="localspace.yaml"
  services:
    api:
      port: 8080
  ```
  ````

- Show commands in `sh` blocks. Do not write a `$` prompt before a command.
- Write a value that the reader must replace in angle brackets: `lo up <workspace>`.
- Start a link to another page with the base of the site: `[templates](/localspace/guides/templates/)`. The build fails when a link points to a page or a heading that does not exist.
- Use link text that says where the link goes. Do not write "click here".
- Draw a flow or a sequence with a `mermaid` code block. The build turns it into a picture.

## Command reference

The pages in **Reference › Commands** are generated from the help text of `lo`. Do not edit these pages. Change the help text in the Go code, then generate the pages again:

```sh
make docs-cli
```

The help text follows the rules on this page too. `make check` fails when the pages and the help text differ.

## Preview the site

To see each change immediately, run the site on your computer:

```sh
make docs-dev
```

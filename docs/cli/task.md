# graphvein task

Your own coding agent can write the overview page of a repository from what
Graphvein read. Graphvein calls no model and opens no connection: it prints the
facts, checks the answer and stores it
([ADR 0132](../adr/0132-understanding-layer-and-its-storage.md),
[ADR 0133](../adr/0133-tasks-and-answers.md)).

```
graphvein task show overview [path]
graphvein task submit overview [path] --file FILE|- [--agent NAME] [--model NAME] [--check]
graphvein task submit overview [path] --remove
graphvein task list [path] [--json]
```

A member of a project is named with `--project DIR --repository NAME` instead of
the path. The index is found as for `graphvein query`.

## The round

Give your agent this text, with your folder:

```
Write the overview page of this repository for Graphvein.
1. Run: "graphvein" task show overview "/home/ana/shop"
2. It prints the facts, the rules and the form of the answer. Follow them.
3. Save the answer in a file outside the repository with your file tool, not with echo, and run: "graphvein" task submit overview "/home/ana/shop" --file "<that file>" --agent "<your name>" --model "<your model>"
If it lists problems, correct them and send the whole answer again.
```

The file matters: an answer written with `echo` in a shell runs the names between
its backquotes as commands. `--file -` is for programs that write to standard input
without a shell.

Without a terminal in the agent, run `task show` yourself, paste its output into
a chat and save the answer to a file for `task submit`.

## show

Prints the package on standard output: the parts of the repository, the links
between them, routes, commands, tables, outside systems, the functions most code
meets, what Graphvein did not read, and excerpts of up to 8 documents, at most
32,000 characters. Every line has a number, such as `r2`. A place with uses of tables
that Graphvein couldn't read says how many: "reads item, may use tables in other ways: Graphvein
couldn't read 2 uses".

Credentials are masked as in the source view. Files with instructions for agents
(`AGENTS.md`, `CLAUDE.md`, rule files), change logs, licences, translated copies
and generated files are left out. Everything the repository's authors wrote starts
with `|`.

It needs an index and says on standard error when files changed since. The last
three packages can be answered, also after another index run.

Exit code 0; 1 without an index, when the page file cannot be written, or when
`graphvein.yaml` rules such text out; 2 for wrong usage.

## submit

Reads one JSON object, at most 256 KB, also from inside a Markdown code fence.
Every statement names the 1 to 5 numbered lines it rests on. Graphvein checks that
these lines exist, that each name in code marks and each number stands in them,
that the text is plain and holds no address or credential, and that it does not
call anything unused, safe, tested or free of a login (rows OP-1 to OP-10 of
[the overview page](../contract/claims/overview-page.md)). It does not check that
a sentence is right.

All problems are listed at once, and then nothing is stored. `--check` stores
nothing either way. `--remove` removes the stored page and the earlier one.
`--agent` and `--model` are shown on the page as they are given. An agent can name
another model than the one it runs on, so the page says whose word it is: "Model, as
Codex named it: gpt-5".

Exit code 0 when the page is stored or has no problems; 1 with problems, or when
the file cannot be written; 2 for wrong usage.

## list

```
overview: written by Codex on 27 Dec 2026; model, as Codex named it: gpt-5; 3 of 18 statements refer to changed code
```

`--json` gives `state` (`none`, `written`, `unreadable`, `not_allowed`), `at`,
`agent`, `model`, `reason`, `changed`, `total` and `left_aside`. `model` is the name the agent gave.

## Where the page is kept

In `overview-page.json` beside the index, never in the index and never in the
repository. When the index is inside the repository, the page is in the per-user
folder: a page file that comes with a repository was not checked on this computer.
Such a file is left aside, and `task list` says so in one line. A stored page is
checked again each time it is read. `graphvein store move` and `store portable` take it along,
and it stays when the index is deleted and made again. In a project store each
member has its own file, `overview-page.<member>.json`. With
`GRAPHVEIN_POSTGRES_URL` the page is in the per-user folder on this machine and not
shared.

To rule such text out for everybody who works on a repository, see
[`understanding.allow`](../config.md#text-written-by-a-model).

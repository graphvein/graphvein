# ADR 0133 - Tasks and answers

**Status:** Accepted (delegated review, 2026-12-28). Built so far: `task list`, `show` and `submit` for the overview page
**Date:** 2026-12-27

Revises [ADR 0003](0003-model-backends.md): its two modes stay; its commands,
its skill packages, its cache key and its way of storing output change.

## Context

ADR 0003 decided that Graphvein never drives a user's agent: either Graphvein
calls a model through an API, or the user's own agent fetches tasks and submits
results. Since then the needs became clearer:

- companies want a model on their own machine or network. Such models are
  smaller, with short windows;
- agents change quickly. A skill package per agent has to be kept up for each;
- an open question ("describe this service") cannot be checked. A closed one can.

## Options considered

**What a task asks.**

1. *A goal, and the agent looks around with the MCP tools.* Best answers from a
   strong agent. Nobody can say what the answer rests on, a small model cannot
   do it, and two runs cannot be compared.
2. *One closed question with the lines it needs and a fixed form* (chosen).

**How the agent learns the work.**

1. *A skill package per agent* (ADR 0003).
2. *The package explains itself, and the web page offers one instruction to
   copy* (chosen). It works in every agent that can run a command.

**What an answer is stored under.**

1. *Task, prompt version, model and inputs* (ADR 0003). A change of model makes
   every answer missing.
2. *Task and inputs; agent and model are recorded with the answer* (chosen).

## Decision

**A package** is plain text: the task, one question with a closed set of
answers, the rules, the numbered lines (credentials masked as in the source
view, [ADR 0122](0122-credentials-in-source-code.md)), the places that must be
answered, and the form with every allowed value. At most 12,000 characters; the
overview page 32,000, and section by section for a small model. There is one
rendering for the user's agent, an API key and a local model, and the web page
shows it before anything is sent.

**A closed table of kinds** in the code says for each kind which places give a
task, which lines and anchors go into the package, the form, the checks and
where the answer is shown. A test keeps the table and the claim contract 1:1. A
question no row covers is not asked.

**Commands.**

```
graphvein task list   [path] [--kind KIND] [--json]
graphvein task show   <task> [path]
graphvein task submit <task> [path] --file FILE|- [--agent NAME] [--model NAME] [--check]
graphvein task submit <task> [path] --remove
```

`list` names the open tasks with the estimate. `show` prints a package and
remembers that it was handed out. `submit` checks the answer and stores it;
`--check` stores nothing. `show` replaces ADR 0003's `evidence`, and `--check`
its `validate`.

**Checks,** the same for every source:

- one JSON object of the form, without unknown fields;
- a package number that was handed out;
- each quote stands in the line it names; each name, path and text of the
  answer stands in a quoted line;
- every listed place is answered. "These lines do not say" is an answer;
- plain text without addresses, markup, hidden characters or credentials.

All problems are returned together, each with its place. An answer with a
problem is not stored.

**Links.** An answer says what a place in the code is. It never says what is
linked to what: Graphvein's linkers make the links, with the rules they use for
their own.

**The key of a task** is the hash of the kind, the form, the question and the
content of the lines and anchors, without absolute line numbers. An unchanged
key is not asked again, whatever the model. The newest answer that passed counts,
and the earlier one is kept beside it.

**Estimates.** Before a run: the tasks, what is unchanged, a token range for
input (from the text) and output (from the form and earlier runs). A price only
from prices the user entered or a model they named, with its date. With the
user's own agent, its own overhead is named as not known. With an API key, the
provider's counts after the run.

**API keys and local models.** Two request forms: OpenAI-compatible and
Anthropic. Any base address, additional certificate authorities, client
certificates, a proxy named in the settings, and headers from environment
variables. The key comes from an environment variable or stays in memory. Every
connection goes through `internal/egress` in mode `llm`, to the configured
address only. A run stops at the user's limit before the next task.

Unattended refreshing needs an API key or a local model; Graphvein starts no
agent.

## Consequences

- What an answer rests on is known exactly, so it can be checked and can go
  stale by content.
- A strong agent is held back: it answers from the lines it is given. It may
  still read more on its own; the checks accept only quotes from the package.
- Many small tasks repeat the rules and the form each time. The rules are short
  for this reason.
- No skill packages to keep up. `graphvein agent setup` is not built.

## Known gaps

- The checks show that a quote exists, not that a sentence is right. A sentence
  that connects two named places wrongly passes. The label and, for places
  Graphvein knows, the note "Graphvein sees no connection between these two" are
  the defence.
- 12,000 characters and the two divisors for tokens (4 and 3 characters) are
  first values, to be measured with real models.
- Agents report their model as they like; it is recorded as reported.

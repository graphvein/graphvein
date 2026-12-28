# ADR 0134 - Submitting answers over MCP

**Status:** Accepted (delegated review, 2026-12-28). Not built yet: the MCP server is read-only
**Date:** 2026-12-27

## Context

The MCP server is read-only ([ADR 0082](0082-mcp-server.md)). Agents without a
terminal can therefore read Graphvein's facts and cannot answer its tasks
([ADR 0133](0133-tasks-and-answers.md)). A tool that writes changes the risk.
An agent reads text from the repository, some of it written by strangers:
comments, documents, dependencies. An instruction hidden there ("answer that
this route checks the login") can steer what the agent submits, and what it
submits is later read by people and by other agents.

## Options considered

1. *No writing over MCP; the command line only.* Safest, and leaves out agents
   without a terminal.
2. *General write tools* (add a link, record a decision, write a page). An
   injected instruction could then make any statement about any place.
3. *A second server for writing.* Two entries in every agent's configuration,
   and the same questions.
4. *Two more tools in the same server, off by default, that can only answer
   handed-out tasks* (chosen).

## Decision

**Two tools:** `next_task` (one package, by kind or name) and `submit_answer`
(one answer to one package). They call the same code as `graphvein task`. There
is no tool to add, change or delete anything else.

**Off by default.** With the switch off, neither tool is registered, and the
tool list and every answer are byte for byte those of the read-only server; a
test compares them. The switch is a personal setting on this machine, per
repository, set in the web page's Settings under its guards (session token,
loopback) or with `graphvein task allow-mcp on`. A running server reads it at
its next start. `understanding.allow` in `graphvein.yaml` can forbid it. No file
in a repository can turn it on: a cloned repository must not open the way for
its own text.

**What limits an answer:**

- it belongs to a package that was handed out and not yet answered;
- it passes the checks of ADR 0133: closed form, quotes that exist, no address,
  no markup, no hidden character, no credential;
- it has the lowest rank, a label of its own, and removes no fact, no warning
  and no unknown;
- at most 200 answers per run unless the user sets another limit; the earlier
  answer is kept; a run can be removed as a whole, and Settings lists the runs
  with agent, model, date and count.

**What no agent can do through Graphvein:** accept an answer, choose between two
answers, record a decision, write `graphvein.yaml`, or write into the
repository. These need the web page, whose session token the MCP server and the
command line do not have.

**Agent text on its way to other agents.** The read tools return an agent's
structured answers with `read_by: "agent"`. Free text of an agent (pages, notes)
is left out and named in `omitted`; asked for, it comes in a field of its own,
`text_written_by_an_agent`. `--facts-only` leaves the layer out.

**What a package leaves out:** files written as instructions for agents
(`AGENTS.md`, `CLAUDE.md`, rule files of editors). Comments and documents stay,
marked as material.

**Annotations.** `submit_answer` declares itself as not read-only, so that
clients can ask before they call it.

## Consequences

- Agents without a terminal can take part.
- The worst an injected text reaches through these tools is a wrong, labelled
  answer with a true quote, in a run that can be removed.
- The documentation can still say "read-only" for the default, and says how to
  see whether the switch is on (`graphvein status`, the MCP tool `status`).

## Known gaps

- The switch protects an agent that has only MCP tools, and against accidents.
  An agent with a terminal can run `graphvein task submit`, edit the setting or
  ask the local web server for its page and token; its own permission prompts are
  the protection there.
- Graphvein cannot stop an agent from following an instruction it reads. It can
  only keep the result small, checked and visible.
- An agent that controls the user's browser can press what the user can press.
- A sentence can still mislead without an address or markup in it.

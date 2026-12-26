# How we measured

We asked Graphvein and two similar tools the same 35 questions about five
open-source projects, and compared each answer with the source code. We ask
the same questions for every release. Graphvein v0.4.2, our release before this
one, is in the tables as a baseline.

## Results

Run on {run-date}.

{chart}

Graphvein's answers came mostly from its text search, which is new in v0.4.3:
of its 346 calls, 211 were text searches, 57 asked for callers and 44 read
source.

### Items

Many questions ask for a list. This table counts the listed items, over all
three answers to each question.

{items}

"Struck out" are items that the tool's own output did not show. The model may
know a public project by heart, so they count neither as right nor as wrong.

### Tokens and cost

{cost}

- **Per answer:** the average over all answers, right or wrong. A tool that
  gives up early looks cheap here.
- **Per right answer:** everything the agent used, divided by the number of
  right answers.
- **Where every tool was right:** the average over the {same-right} answers
  that all tools got right, so each tool did the same work.

Tokens are everything the agent read, text it read again included, and
everything it wrote. The dollars are list prices, as the agent's program
reports them, where text read again is priced at a tenth.

## How the questions were asked

Seven kinds of question, five of each. Every kind is shown.

{kinds}

- A question is worded as a developer would ask it. It names no tool and can
  be answered from the source code alone. Some have "none" as the right
  answer.
- The questions were fixed on 24 December 2026, before any tool was asked one
  of them.
- The same agent put them to every tool, with the same instructions:
  {agent-model}.
- Each question was asked three times for each tool, each time in a new
  conversation. The verdict shown is the one most of the three answers got.
  {split-questions}
- The agent had the question and that tool's MCP server, and nothing else: no
  shell, no files, no web access. It could call the tool at most four times.
- It was told to answer only from what the tool returned, and otherwise to say
  what it could not find out.

## What counts as right

The expected answers were written from the source code, with the file and
line for each item, before any tool was run for this comparison. The names of
the tools were replaced by letters before the answers were judged. The judge was
a language model, Claude Opus 5.6. It listed the right, missed and wrong items
of each answer, and a script set the verdict from the lists.

| Verdict | When |
|---|---|
| Right | Every expected item and no wrong one. Where nothing is expected: "none". |
| Partly right | At least one expected item, but some are missing or some are wrong. |
| Didn't know | No expected and no wrong item, and the answer says that it could not find out. |
| No answer | The tool failed, or its output does not address the question. |
| Wrong | Only wrong items, or "none" although there are some. |

- Second judgement: {second-judge}
- Corrections to the expected answers: {corrections}

## Versions

### The tools

For the other tools we took the newest stable release that was at least 14
days old on the day of the run. Each tool was started as its own README
describes, with its default settings.

{tools}

- Machine: {machine}
- Indexing: {index-failures}

### The projects

Each project was read at one fixed commit. None of the five had been used to
build or tune Graphvein when the questions were written.

{projects}

Crawl4AI's licence asks for this credit: "This product includes software
developed by UncleCode (<https://x.com/unclecode>) as part of the Crawl4AI
project (<https://github.com/unclecode/crawl4ai>)." Graphvein contains none of
its code; it was only read for this comparison.

## Reading the result

- **General questions.** They are what a developer asks about an unfamiliar
  codebase, and were not written around the features of any tool. One of the
  seven kinds, queues, is something Graphvein has no facts about; it answered
  those with its text search.
- **Five languages:** Go, TypeScript, Java, Rust and Python. The other tools
  also read languages that are not part of this comparison, such as PHP, Ruby,
  Kotlin and C#.
- **The same conditions for every tool:** the same agent, the tool's default
  settings and at most four calls for a question.
- **Five questions of each kind,** so read the counts, not percentages. How
  many frontend calls Graphvein links in whole projects is measured
  separately: 87% to 96% in three projects
  ([how many calls are linked](/docs/evidence/link-precision/#how-many-calls-are-linked)).

## Check it yourself

We wrote the questions and the expected answers from the source code, before
any tool was run for this comparison. An item that only one tool found was
checked against the source code before it was called wrong. If you find a
mistake, please [open an issue](https://github.com/graphvein/graphvein/issues).

The questions, expected answers, answers and verdicts of this run are public:
{evidence}. The complete outputs of the tools are attached to the v0.4.3 release
as `question-run-v0.4.3.tar.gz`.

## Every question

{questions}

Method on this page checked against the record of the run: {method-checked}

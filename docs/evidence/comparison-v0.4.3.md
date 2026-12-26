# Comparison with similar tools: the data

The questions, expected answers, answers and verdicts behind
[How we measured](https://graphvein.com/how-we-measured/), run on
26 December 2026. That page says how the questions were asked and judged.

| file | what it holds |
|---|---|
| [questions.json](data/comparison-v0.4.3/questions.json) | the 35 questions as the agent got them, with the note on what counts |
| [expected-answers.jsonl](data/comparison-v0.4.3/expected-answers.jsonl) | the expected items, each with file, line and the source text there |
| [answers.jsonl](data/comparison-v0.4.3/answers.jsonl) | 420 answers (35 questions, four tools, three times): the text, the listed items, the calls to the tool, tokens and cost |
| [verdicts.jsonl](data/comparison-v0.4.3/verdicts.jsonl) | for each question and round, what the judge found right, missed and wrong in each answer, and its doubts |

In the data, `graphvein` is the build for v0.4.3 and `graphvein-0.4.2` the
release before it. `truth` in a question names the expected answer. The verdict
`correct` is "right" on the page, and `does not know` is "didn't know". The
verdict of a question is the one that two of its three answers got.

What the tools returned, word for word, is not in the repository: it is 54 MB and
holds source code of the five projects. It is attached to the v0.4.3 release as
`question-run-v0.4.3.tar.gz`.

## Credits

The files quote single lines of these projects, at the commits named on the
page:

| project | licence |
|---|---|
| [jitsucom/jitsu](https://github.com/jitsucom/jitsu) | MIT |
| [microcks/microcks](https://github.com/microcks/microcks) | Apache-2.0 |
| [lmnr-ai/lmnr](https://github.com/lmnr-ai/lmnr) | Apache-2.0 |
| [unclecode/crawl4ai](https://github.com/unclecode/crawl4ai) | Apache-2.0 with an attribution requirement |
| [doobidoo/mcp-memory-service](https://github.com/doobidoo/mcp-memory-service) | Apache-2.0 |

This product includes software developed by UncleCode
(<https://x.com/unclecode>) as part of the Crawl4AI project
(<https://github.com/unclecode/crawl4ai>).

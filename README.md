# tentacle agent-bench tasks

The 7 original tasks written for the [tentacle benchmarks](https://tentacle.so/benchmarks/), where coding agents
(tentacle, pi, opencode) run on local models under the same conditions and are graded by tests.
The other tasks of those campaigns come from [Terminal-Bench 2](https://github.com/harbor-framework/terminal-bench-2).

Every run of every campaign, failures included, is published as a session on Hugging Face:
[tentacle-so/agent-bench-sessions](https://huggingface.co/datasets/tentacle-so/agent-bench-sessions).

| Task | Stack | What the agent has to do |
|---|---|---|
| [`bun-logq`](bun-logq/) | TypeScript / Bun | fix how a log-query lexer handles Windows paths and escaped backslashes in quoted strings and saved searches |
| [`go-gatepol`](go-gatepol/) | Go | fix a rate-limit policy engine where one customer's override leaks into the defaults of every other customer |
| [`go-ledgerd`](go-ledgerd/) | Go | fix a concurrent event importer that, under autoscaling, applies account events out of order and drops them as sequence gaps |
| [`py-bgraph`](py-bgraph/) | Python | fix a dependency-graph tool that became orders of magnitude slower after labels were rewritten to their short forms |
| [`py-payroll`](py-payroll/) | Python | refactor a long payslip function into a rule engine without changing a single result |
| [`rs-kvlog`](rs-kvlog/) | Rust | fix a log-structured key-value store that corrupts non-ASCII values and then refuses to reopen |
| [`ts-billing`](ts-billing/) | TypeScript / Node | add tiered pricing (graduated and volume) to a billing library |

## Layout of a task

- `PROMPT.md` — exactly what the agent receives.
- `base-src/` — the repository the agent starts from (inside the container it is `/work/repo`, one commit).
- `hidden/` — the hidden test suite: copied over the agent's tree after the run; the agent never sees it.
- `Dockerfile` — the task image (everything preinstalled; the run itself has no network).
- `task.env` — how the grader runs it (paths are relative to the original harness, where tasks live under `tasks/`).
- `base-test-names.txt`, `grader-verify-*.txt` — the test names the grader expects before and after.

A run passes only if the task's hidden suite passes after the agent stops.

**Reference solutions are deliberately not published**, so that the tasks stay useful as an evaluation.

## Licence

Apache-2.0 (see `LICENSE`). The tasks are original code written for this benchmark.

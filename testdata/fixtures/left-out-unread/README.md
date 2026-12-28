# left-out-unread fixture

ADR 0144, rows CR-48 and CR-51 of `docs/contract/claims/couldnt-read.md`: what
is said where a line of `.graphveinignore` would add, or does add, nothing. All
code is written for this fixture. `scantest.Checkout` restores the names, as for
`left-out-folders`; `_graphveinignore` is `.graphveinignore` in the checkout.

| Folder | Expected |
|---|---|
| `ui/dist` | left out and named; it holds Vue and Svelte only, so no line is offered |
| `gen/build` | included by `.graphveinignore`; Git tracks no file in it, which is said |

# Next.js route handler forms

Fixture of rows SH-N4, SH-N8 and SH-N31 of the
[Next.js route shape claim contract](../../../docs/contract/claims/route-shape-nextjs.md):
25 App Router handlers, each reading the query or the body in one form and
answering with it. Every file is written for this repository.
`nextjs-shape-forms.golden.json` holds one line per route, and
`scripts/oracle/nextjs_shape/forms.sh` runs them on Next.js 14.1.0, 15.5.4
and 16.2.10.

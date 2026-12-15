# outbound-docs fixture (skeleton, ADR 0107)

Planned fixture for row SI-7 of the outbound HTTP claim contract
(`docs/contract/claims/outbound-http.md`): Python documentation examples
that call the repository's own server. Skeleton only: no source files and
no golden yet.

Planned cases: a FastAPI server; under `docs/`, `requests.get(f"{base}/api/v1/flows")`
with `base = os.environ.get("APP_URL")` (SI-7 with the suffix tier); a copy under `versioned_docs/version-1.0/` (SI-7 with VD-L1); the
same call outside a documentation folder (SI-6, `unplaced`, the docs
route as its suggested target); a documentation example calling a
public host (SI-E1, an external system).

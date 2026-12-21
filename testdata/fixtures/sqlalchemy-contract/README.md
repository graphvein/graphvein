# sqlalchemy-contract fixture

Forms of the SQLAlchemy claim contract (`docs/extract/schema-sqlalchemy.md`,
T101, ADR 0110) that the oracle fixture (`../sqlalchemy-models`) does not
hold because they refuse, mark or fail: a type outside T1, provable
import failures (SA-P1, in `failures.py`: a failing class withdraws every
table of its module), DeferredReflection and an imperative mapping
(SA-U1), a `declared_attr` column (SA-M4), an unread statement and a class
decorator (D), a value that may be a column (SA-M3's refusal), a
mutation site and a DDL hook (SA-X2), and a table whose name a migration
set also defines (SA-L3, given by the test). `TestSQLAlchemyClaimContract`
links it with the oracle fixture; `TestSQLAlchemyLinkFixture` checks its
records against `../sqlalchemy-contract.golden.json`. The oracle never
imports it.

`requirements.txt` pins the releases the rows read. No file here is an
ignore file or matches the repository's ignore rules.

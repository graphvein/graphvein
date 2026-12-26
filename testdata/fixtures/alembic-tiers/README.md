# alembic-tiers fixture (ADR 0111)

What rests on the inferred tier, read from the stored records
(`internal/index`, TestAlembicTiers).

- `guards/`: operations under a guard on the inspector (AL-A1): a table made
  under it, and changes of tables made before it. `r2` changes one of them
  again without a guard.
- `application/`: a condition that calls the application's own code (AL-A3):
  every record of the set rests on it.

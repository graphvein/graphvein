"""SA-P1 (F10): a Core constraint naming a keyed column by its name
(ConstraintColumnNotFoundError)."""
from sqlalchemy import Column, Integer, MetaData, Table, UniqueConstraint

metadata = MetaData()

core = Table(
    "core",
    metadata,
    Column("x", Integer, key="y", primary_key=True),
    UniqueConstraint("x"),
)

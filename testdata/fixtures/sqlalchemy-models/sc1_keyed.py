"""SC-1 (F10): a Core table's constraints and foreign key strings name
columns by key=; the facts are over the column names."""
from sqlalchemy import Column, ForeignKey, Integer, MetaData, Table, UniqueConstraint

metadata = MetaData()

core = Table(
    "core",
    metadata,
    Column("x", Integer, key="y", primary_key=True),
    Column("z", Integer, key="w"),
    UniqueConstraint("w"),
)

child = Table(
    "core_child",
    metadata,
    Column("id", Integer, primary_key=True),
    Column("core_x", Integer, ForeignKey("core.y")),
)

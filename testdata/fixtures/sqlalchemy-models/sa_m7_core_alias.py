"""SA-M7: a functools.partial alias of Column in a Core Table call."""
from functools import partial

from sqlalchemy import Column, Integer, MetaData, String, Table

NotNull = partial(Column, nullable=False)

metadata = MetaData()

items = Table(
    "items",
    metadata,
    NotNull("id", Integer, primary_key=True),
    NotNull("name", String(30)),
    NotNull("note", String, nullable=True),
)

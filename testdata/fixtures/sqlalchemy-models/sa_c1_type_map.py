"""SA-C1: the default annotation type map (sqltypes._type_map)."""
import datetime
import decimal
import uuid
from typing import Optional

from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Everything(Base):
    __tablename__ = "everything"

    id: Mapped[int] = mapped_column(primary_key=True)
    s: Mapped[str]
    b: Mapped[bool]
    raw: Mapped[bytes]
    amount: Mapped[decimal.Decimal]
    day: Mapped[datetime.date]
    at: Mapped[datetime.datetime]
    clock: Mapped[datetime.time]
    span: Mapped[datetime.timedelta]
    key: Mapped[uuid.UUID]
    maybe: Mapped[Optional[str]]
    union_none: Mapped[int | None]

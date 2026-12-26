"""Refusals of SA-M8 (aliases), SA-M9 (helpers), SA-M10 and SA-C2b."""
import os
from typing import Annotated, Optional

from sqlalchemy import JSON, Column, ForeignKey, Integer, MetaData, String, Table
from sqlalchemy.ext.mutable import MutableDict
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column

from helpers import MARK, make_column

Documented = Annotated[Optional[str], mapped_column(String(5)), "a note"]
Marked = Annotated[str, MARK]
Inner = Annotated[str, mapped_column(String(6))]
Nested = Annotated[Inner, 1]
if os.environ.get("WIDE"):
    Width = Annotated[str, mapped_column(String(90))]
else:
    Width = Annotated[str, mapped_column(String(10))]
Twice = Annotated[int, mapped_column(primary_key=True)]
Twice = Annotated[int, mapped_column(index=True)]
SIZE = 12


class Own(MutableDict):
    @classmethod
    def as_mutable(cls, sqltype):
        return "renamed"


def two_returns(flag):
    if flag:
        return Column(Integer)
    return Column(String(3))


def rebound(name, length):
    length = length * 2
    return Column(name, String(length))


def forwarded(name, **options):
    return Column(name, Integer, **options)


def variadic(*args, kind=None):
    return Column(*args, info=kind)


def nested():
    return make_column()


class Base(DeclarativeBase):
    pass


class Unread(Base):
    __tablename__ = "unread"

    id: Mapped[int] = mapped_column(primary_key=True)
    documented: Mapped[Documented] = mapped_column()
    documented_only: Mapped[Documented]
    marked: Mapped[Marked] = mapped_column(String(4), nullable=False)
    nested_alias: Mapped[Nested] = mapped_column()
    width: Mapped[Width] = mapped_column()
    twice: Mapped[Twice] = mapped_column()
    forward: Mapped["Inner"] = mapped_column()
    own = Column(Own.as_mutable(JSON))
    flagged = two_returns(True)
    deep = nested()
    resized = rebound("resized_name", 4)
    sized = rebound(name="sized_name", length=SIZE)
    passed = forwarded("passed_name", unique=True)
    relayed = forwarded(os.environ["COLUMN"])
    many = variadic("many_name", Integer)
    spread = rebound(*os.environ)
    lit = Column(5)
    keyed = Column(os.environ["KIND"], ForeignKey("unread.id"), key="keyed")


unread_metadata = MetaData()
unread_core = Table("unread_core", unread_metadata, Column("id", Integer, primary_key=True), make_column(), nested())

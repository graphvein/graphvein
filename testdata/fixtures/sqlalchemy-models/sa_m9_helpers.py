"""SA-M9: one-level module functions returning a column."""
import functools

from sqlalchemy import Column, ForeignKey, Integer, MetaData, String, Table
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column

Required = functools.partial(Column, nullable=False)


def big_key():
    """A docstring is no other statement."""
    return Column(Integer, primary_key=True)


def text_column(name, length=20, unique=False):
    return Column(name, String(length), unique=unique)


def reference(target: str, *, ondelete: str = "CASCADE"):
    return mapped_column(ForeignKey(target, ondelete=ondelete), nullable=False)


def required_text(length):
    return Required(String(length))


def typed_column(kind):
    return Column(String(5), info={"kind": kind}, index=True)


class Base(DeclarativeBase):
    pass


class Parent(Base):
    __tablename__ = "m9_parent"

    id = big_key()
    label = text_column("parent_label", unique=True)
    short = text_column("short", 8)


class Child(Base):
    __tablename__ = "m9_child"

    id = big_key()
    parent_id: Mapped[int] = mapped_column(ForeignKey("m9_parent.id"))
    other_id = reference("m9_parent.id")
    third_id = reference("m9_parent.id", ondelete="SET NULL")
    note = required_text(12)
    kind = typed_column(kind=object())


core_metadata = MetaData()
core = Table("m9_core", core_metadata, Column("id", Integer, primary_key=True), text_column("word", length=4))

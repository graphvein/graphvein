"""SA-C3: primary keys that are nullable in the metadata, per dialect."""
from typing import Optional

from sqlalchemy import Column, Integer, PrimaryKeyConstraint, String, Table
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class LegacyKey(Base):
    __tablename__ = "legacy_key"

    id = Column(Integer, primary_key=True, nullable=True)
    label = Column(String(20), nullable=False)


class OptionalText(Base):
    __tablename__ = "optional_text"

    code: Mapped[Optional[str]] = mapped_column(String(8), primary_key=True)
    note: Mapped[Optional[str]]


class CompositeKey(Base):
    __tablename__ = "composite_key"

    a: Mapped[int] = mapped_column(primary_key=True)
    b: Mapped[str | None] = mapped_column(String(4), primary_key=True)


class ConstraintKey(Base):
    __tablename__ = "constraint_key"
    __table_args__ = (PrimaryKeyConstraint("x", "y"),)

    x = Column(Integer, nullable=True)
    y = Column(Integer)


core_key = Table(
    "core_key",
    Base.metadata,
    Column("k", Integer, primary_key=True, nullable=True),
    Column("v", String(10)),
)

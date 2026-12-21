"""Provable import failures (SA-P1): the module cannot be imported, so no
table of it is claimed (a module of its own: the failure withdraws every
table of the module)."""
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class NoName(Base):
    id: Mapped[int] = mapped_column(primary_key=True)


class NoKey(Base):
    __tablename__ = "no_key"

    label: Mapped[str]

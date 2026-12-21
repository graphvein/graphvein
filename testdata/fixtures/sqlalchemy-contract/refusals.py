"""Refusal, marker and failure rows of the SQLAlchemy contract."""
from sqlalchemy import Column, Integer, MetaData, Table, UniqueConstraint, event
from sqlalchemy.dialects.postgresql import JSONB
from sqlalchemy.ext.associationproxy import AssociationProxy, association_proxy
from sqlalchemy.ext.declarative import DeferredReflection
from sqlalchemy.orm import DeclarativeBase, Mapped, declared_attr, mapped_column, registry

from helpers import make_column, tag_class


class Base(DeclarativeBase):
    pass


class Overlap(Base):
    __tablename__ = "overlap"

    id: Mapped[int] = mapped_column(primary_key=True)
    payload = mapped_column(JSONB)
    payload_keys: AssociationProxy[list[str]] = association_proxy("payload", "keys")


class Reflected(DeferredReflection, Base):
    __tablename__ = "reflected"


class Declared(Base):
    __tablename__ = "declared"

    id: Mapped[int] = mapped_column(primary_key=True)

    @declared_attr
    def extra(cls) -> Mapped[int]:
        return mapped_column(Integer)


class Helper(Base):
    __tablename__ = "helper"

    id: Mapped[int] = mapped_column(primary_key=True)
    other = make_column()
    for _name in ("a", "b"):
        pass


@tag_class
class Decorated(Base):
    __tablename__ = "decorated"

    id: Mapped[int] = mapped_column(primary_key=True)
    label: Mapped[str]


Overlap.__table__.append_constraint(UniqueConstraint("payload"))
event.listen(Decorated.__table__, "after_create", lambda *a: None)

imperative_metadata = MetaData()
imperative_table = Table("imperative", imperative_metadata, Column("id", Integer, primary_key=True))


class Imperative:
    pass


mapper_registry = registry()
mapper_registry.map_imperatively(Imperative, imperative_table)

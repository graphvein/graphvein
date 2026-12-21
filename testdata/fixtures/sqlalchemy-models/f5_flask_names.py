"""F5: Flask-SQLAlchemy generated names and inheritance (SA-N3)."""
from flask_sqlalchemy import SQLAlchemy
from sqlalchemy import ForeignKey, Integer
from sqlalchemy.orm import Mapped, mapped_column

db = SQLAlchemy()


class Named:
    __tablename__ = "from_mixin"
    id: Mapped[int] = mapped_column(primary_key=True)


class HTTPRequestLog(db.Model):
    id: Mapped[int] = mapped_column(primary_key=True)
    path: Mapped[str]


class FromMixin(Named, db.Model):
    note: Mapped[str]


class Parent(db.Model):
    __tablename__ = "pp"
    id: Mapped[int] = mapped_column(primary_key=True)
    kind: Mapped[str]
    __mapper_args__ = {"polymorphic_on": "kind", "polymorphic_identity": "p"}


class Q(Parent):
    id: Mapped[int] = mapped_column(Integer, ForeignKey("pp.id"), primary_key=True)
    extra: Mapped[str]
    __mapper_args__ = {"polymorphic_identity": "q"}


class R(Parent):
    other: Mapped[int] = mapped_column(nullable=True)
    __mapper_args__ = {"polymorphic_identity": "r"}


class AbstractThing(db.Model):
    __abstract__ = True
    id: Mapped[int] = mapped_column(primary_key=True)


class ConcreteThing(AbstractThing):
    title: Mapped[str]

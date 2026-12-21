"""SA-M4b: __mapper_args__ polymorphic_load leaves the claimed facts as
they are without it."""
from typing import Optional

from sqlalchemy import ForeignKey
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Animal(Base):
    __tablename__ = "animal"

    id: Mapped[int] = mapped_column(primary_key=True)
    kind: Mapped[str]

    __mapper_args__ = {"polymorphic_on": "kind", "polymorphic_identity": "animal", "polymorphic_load": "inline"}


class Dog(Animal):
    __tablename__ = "dog"

    id: Mapped[int] = mapped_column(ForeignKey("animal.id"), primary_key=True)
    bark: Mapped[str]

    __mapper_args__ = {"polymorphic_identity": "dog", "polymorphic_load": "selectin"}


class Cat(Animal):
    lives: Mapped[Optional[int]]

    __mapper_args__ = {"polymorphic_identity": "cat", "polymorphic_load": "inline"}


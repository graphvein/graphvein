"""F3: single-table inheritance (SA-N2): subclass columns join the parent table."""
from typing import Optional

from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Employee(Base):
    __tablename__ = "employee"

    id: Mapped[int] = mapped_column(primary_key=True)
    kind: Mapped[str]

    __mapper_args__ = {"polymorphic_on": "kind", "polymorphic_identity": "employee"}


class Manager(Employee):
    reports: Mapped[Optional[int]]

    __mapper_args__ = {"polymorphic_identity": "manager"}


class Engineer(Employee):
    level: Mapped[int] = mapped_column(nullable=True)

    __mapper_args__ = {"polymorphic_identity": "engineer"}

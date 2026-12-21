"""Part A proposals: if TYPE_CHECKING blocks (SA-M6) and declared_attr
relationships (SA-M4a) add no column."""
from typing import TYPE_CHECKING

from sqlalchemy import ForeignKey
from sqlalchemy.orm import DeclarativeBase, Mapped, declared_attr, mapped_column, relationship


class Base(DeclarativeBase):
    pass


class Account(Base):
    __tablename__ = "account"
    id: Mapped[int] = mapped_column(primary_key=True)


class HasAccount:
    account_id: Mapped[int] = mapped_column(ForeignKey("account.id"))

    @declared_attr
    def account(cls) -> Mapped[Account]:
        return relationship(Account)


class Invoice(HasAccount, Base):
    __tablename__ = "invoice"
    id: Mapped[int] = mapped_column(primary_key=True)
    kind: Mapped[str]
    if TYPE_CHECKING:
        total: Mapped[int]

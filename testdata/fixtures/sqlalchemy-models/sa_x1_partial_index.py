"""SA-X1: an Index carrying a dialect predicate keyword (postgresql_where,
sqlite_where, any <dialect>_where) is a partial index: it holds only for the
rows the predicate selects, so neither the index nor a unique fact over its
columns is claimed, and the constraint set is partial. The plain index of
the same table is still claimed."""
from sqlalchemy import Column, Index, Integer, MetaData, String, Table, text
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Account(Base):
    __tablename__ = "account"
    __table_args__ = (
        Index("ix_account_email_live", "email", unique=True, postgresql_where=text("deleted IS NULL")),
        Index("ix_account_handle_live", "handle", unique=True, sqlite_where=text("deleted IS NULL")),
        Index("ix_account_name", "name"),
    )
    id: Mapped[int] = mapped_column(primary_key=True)
    email: Mapped[str] = mapped_column(String(80))
    handle: Mapped[str] = mapped_column(String(40))
    name: Mapped[str] = mapped_column(String(40))
    deleted: Mapped[int | None]


core = MetaData()

ledger = Table(
    "ledger",
    core,
    Column("id", Integer, primary_key=True),
    Column("ref", String(20), nullable=False),
    Column("closed", Integer),
    Index("ix_ledger_ref_open", "ref", unique=True, postgresql_where=text("closed IS NULL"), sqlite_where=text("closed IS NULL")),
)

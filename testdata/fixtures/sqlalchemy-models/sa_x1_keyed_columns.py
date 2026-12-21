"""SA-X1 (F9): __table_args__ strings name columns by key in table.c (the
column name unless key= is given), never by attribute name."""
from sqlalchemy import Column, ForeignKey, Index, Integer, String, UniqueConstraint
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Keyed(Base):
    __tablename__ = "keyed"
    __table_args__ = (
        UniqueConstraint("db_name", name="uq_keyed_db_name"),
        Index("ix_keyed_col_other", "col_other"),
        Index("ix_keyed_code", "k_code", unique=True),
        {"comment": "keyed columns"},
    )
    id: Mapped[int] = mapped_column("kid", primary_key=True)
    name: Mapped[str] = mapped_column("db_name", String(20))
    other = Column("col_other", Integer)
    code: Mapped[str] = mapped_column("db_code", String(8), key="k_code")


class Ref(Base):
    __tablename__ = "keyed_ref"
    id: Mapped[int] = mapped_column(primary_key=True)
    keyed_id: Mapped[int] = mapped_column(ForeignKey("keyed.kid"))

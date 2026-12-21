"""SA-P1 (F9): an Index naming the attribute, not the column."""
from sqlalchemy import Column, Index, Integer
from sqlalchemy.orm import DeclarativeBase


class Base(DeclarativeBase):
    pass


class K(Base):
    __tablename__ = "k"
    __table_args__ = (Index("ix_k_other", "other"),)
    id = Column(Integer, primary_key=True)
    other = Column("col_other", Integer)

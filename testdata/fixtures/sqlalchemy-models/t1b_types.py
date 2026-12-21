"""T1b: uppercase generic types, each compared by the oracle."""
from sqlalchemy import BIGINT, BOOLEAN, CHAR, INTEGER, TEXT, TIMESTAMP, VARCHAR
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Upper(Base):
    __tablename__ = "upper_types"

    id: Mapped[int] = mapped_column(INTEGER, primary_key=True)
    big: Mapped[int] = mapped_column(BIGINT)
    flag: Mapped[bool] = mapped_column(BOOLEAN)
    code: Mapped[str] = mapped_column(CHAR(6))
    label: Mapped[str] = mapped_column(VARCHAR(40))
    plain: Mapped[str] = mapped_column(VARCHAR)
    body: Mapped[str] = mapped_column(TEXT)
    at: Mapped[str] = mapped_column(TIMESTAMP)
    at_tz: Mapped[str] = mapped_column(TIMESTAMP(timezone=True))

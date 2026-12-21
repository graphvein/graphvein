"""SA-C2, SA-C5: explicit types and column keywords."""
from sqlalchemy import JSON, BigInteger, DateTime, Numeric, SmallInteger, String, Text, Uuid, func
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Typed(Base):
    __tablename__ = "typed"

    id: Mapped[int] = mapped_column(BigInteger, primary_key=True)
    code: Mapped[str] = mapped_column(String(64), unique=True, index=True)
    body: Mapped[str | None] = mapped_column(Text)
    price: Mapped[float] = mapped_column(Numeric(10, 2), default=0)
    small: Mapped[int] = mapped_column(SmallInteger, server_default="7")
    at: Mapped[str] = mapped_column(DateTime(timezone=True), server_default=func.now())
    doc: Mapped[dict] = mapped_column(JSON, nullable=True)
    ref: Mapped[str] = mapped_column("ref_id", Uuid, nullable=False, comment="external")
    renamed: Mapped[str] = mapped_column(name="other_name", type_=String(10))

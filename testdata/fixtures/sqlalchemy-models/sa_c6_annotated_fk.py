"""SA-C6: an annotated foreign key without a type takes its target's type,
not the annotation's."""
from sqlalchemy import BigInteger, ForeignKey, String
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class Wide(Base):
    __tablename__ = "wide"

    id: Mapped[int] = mapped_column(BigInteger, primary_key=True)
    name: Mapped[str] = mapped_column(String(9), unique=True)


class Narrow(Base):
    __tablename__ = "narrow"

    id: Mapped[int] = mapped_column(ForeignKey(Wide.id), primary_key=True)
    wide_name: Mapped[str] = mapped_column(ForeignKey("wide.name"))


class Chained(Base):
    __tablename__ = "chained"

    id: Mapped[int] = mapped_column(primary_key=True)
    narrow_id: Mapped[int] = mapped_column(ForeignKey("narrow.id"))

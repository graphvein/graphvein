"""SA-M8's refusal: a type statement under a release that resolves it only
through type_annotation_map."""
from sqlalchemy import String
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column

type Word = str | None


class Base(DeclarativeBase):
    pass


class Statement(Base):
    __tablename__ = "statement"

    id: Mapped[int] = mapped_column(primary_key=True)
    word: Mapped[Word] = mapped_column(String(5))
    bare: Mapped[Word]

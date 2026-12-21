"""SA-C6: foreign keys by string, by class attribute, by table column."""
from sqlalchemy import ForeignKey
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column, relationship


class Base(DeclarativeBase):
    pass


class Author(Base):
    __tablename__ = "author"

    id: Mapped[int] = mapped_column(primary_key=True)


class Book(Base):
    __tablename__ = "book"

    id: Mapped[int] = mapped_column(primary_key=True)
    author_id: Mapped[int] = mapped_column(ForeignKey("author.id", ondelete="CASCADE"))
    editor_id: Mapped[int | None] = mapped_column(ForeignKey(Author.id))
    reviewer_id: Mapped[int | None] = mapped_column(ForeignKey(Author.__table__.c.id, ondelete="SET NULL"))
    author: Mapped[Author] = relationship(foreign_keys=[author_id])

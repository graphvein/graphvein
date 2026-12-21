from typing import List

from sqlalchemy import Column, ForeignKey, Table
from sqlalchemy.orm import Mapped, backref, declared_attr, mapped_column, relationship

from app.models import Base

tag_link = Table(
    "tag_link",
    Base.metadata,
    Column("author_id", ForeignKey("author.id"), primary_key=True),
    Column("tag_id", ForeignKey("tag.id"), primary_key=True),
)


class Author(Base):
    __tablename__ = "author"

    id: Mapped[int] = mapped_column(primary_key=True)
    books: Mapped[List["Book"]] = relationship(lazy="joined")
    tags: Mapped[List["Tag"]] = relationship(secondary=tag_link, lazy="selectin")
    notes: Mapped[List["Note"]] = relationship()


class Book(Base):
    __tablename__ = "book"

    id: Mapped[int] = mapped_column(primary_key=True)
    author_id: Mapped[int] = mapped_column(ForeignKey("author.id"))
    shelf_id: Mapped[int] = mapped_column(ForeignKey("shelf.id"))
    shelf: Mapped["Shelf"] = relationship(lazy="joined")


class Shelf(Base):
    __tablename__ = "shelf"

    id: Mapped[int] = mapped_column(primary_key=True)


class Tag(Base):
    __tablename__ = "tag"

    id: Mapped[int] = mapped_column(primary_key=True)


class Note(Base):
    __tablename__ = "note"

    id: Mapped[int] = mapped_column(primary_key=True)
    author_id: Mapped[int] = mapped_column(ForeignKey("author.id"))


class Reviewer(Base):
    __tablename__ = "reviewer"

    id: Mapped[int] = mapped_column(primary_key=True)
    reviews = relationship("Review", backref=backref("reviewer", lazy="joined"))


class Review(Base):
    __tablename__ = "review"

    id: Mapped[int] = mapped_column(primary_key=True)
    reviewer_id: Mapped[int] = mapped_column(ForeignKey("reviewer.id"))


class Vehicle(Base):
    __tablename__ = "vehicle"

    id: Mapped[int] = mapped_column(primary_key=True)
    kind: Mapped[str]
    __mapper_args__ = {"polymorphic_on": "kind", "polymorphic_identity": "vehicle"}


class Truck(Vehicle):
    __tablename__ = "truck"

    id: Mapped[int] = mapped_column(ForeignKey("vehicle.id"), primary_key=True)
    load: Mapped[int]
    __mapper_args__ = {"polymorphic_identity": "truck", "polymorphic_load": "inline"}


class Bike(Vehicle):
    __tablename__ = "bike"

    id: Mapped[int] = mapped_column(ForeignKey("vehicle.id"), primary_key=True)
    gears: Mapped[int]
    __mapper_args__ = {"polymorphic_identity": "bike", "polymorphic_load": "selectin"}


class ShelvedMixin:
    shelf_id: Mapped[int] = mapped_column(ForeignKey("shelf.id"))

    @declared_attr
    def shelf(cls) -> Mapped["Shelf"]:
        return relationship("Shelf", lazy="joined")


class Poster(ShelvedMixin, Base):
    __tablename__ = "poster"

    id: Mapped[int] = mapped_column(primary_key=True)

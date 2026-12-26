"""Classes whose query attribute or load is special (rows CT-P1, CT-P3 and
CT-P6): a query attribute set on the declarative base, single-table
subclasses, SQL expressions loaded with the class and polymorphic joins."""
from sqlalchemy import Column, ForeignKey, Integer, MetaData, String, Table, func, select
from sqlalchemy.ext.hybrid import hybrid_property
from sqlalchemy.ext.indexable import index_property
from sqlalchemy.orm import DeclarativeBase, column_property, declarative_base, relationship, scoped_session, sessionmaker

plain_session = scoped_session(sessionmaker())
metadata = MetaData()
Plain = declarative_base(metadata=metadata)
Plain.query = plain_session.query_property()

pen_marker = Table("pen_marker", metadata, Column("pen_id", ForeignKey("pen.id")), Column("marker_id", ForeignKey("marker.id")))


class first_letter(index_property):
    """Its SQL is used only where a statement names the attribute."""


class Marker(Plain):
    __tablename__ = "marker"
    id = Column(Integer, primary_key=True)
    label = Column(String(20))
    letter = first_letter("label", 0)


class Box(Plain):
    __tablename__ = "box"
    id = Column(Integer, primary_key=True)
    label = Column(String(20))
    pens = relationship("Pen", back_populates="box")


class Pen(Plain):
    __tablename__ = "pen"
    id = Column(Integer, primary_key=True)
    box_id = Column(Integer, ForeignKey("box.id"))
    label = Column(String(20))
    box = relationship("Box", back_populates="pens")
    markers = relationship("Marker", secondary=pen_marker)


class Report(Plain):
    """Every load of the class counts pens."""

    __tablename__ = "report"
    id = Column(Integer, primary_key=True)
    pens = column_property(select(func.count(Pen.id)).scalar_subquery())

    @hybrid_property
    def total(self):
        return 1

    @total.expression
    def total(cls):
        return select(func.count(Pen.id)).scalar_subquery()


class Vehicle(Plain):
    """Every select of the class joins the tables of its subclasses."""

    __tablename__ = "vehicle"
    id = Column(Integer, primary_key=True)
    kind = Column(String(20))
    __mapper_args__ = {"polymorphic_on": kind, "polymorphic_identity": "vehicle", "with_polymorphic": "*"}


class Truck(Vehicle):
    __tablename__ = "truck"
    id = Column(Integer, ForeignKey("vehicle.id"), primary_key=True)
    load = Column(Integer)
    __mapper_args__ = {"polymorphic_identity": "truck"}


class Tool(Plain):
    __tablename__ = "tool"
    id = Column(Integer, primary_key=True)
    kind = Column(String(20))
    __mapper_args__ = {"polymorphic_on": kind, "polymorphic_identity": "tool"}


class Hammer(Tool):
    """A single-table subclass: its rows are in tool."""

    weight = Column(Integer)
    __mapper_args__ = {"polymorphic_identity": "hammer"}


class Twice(Plain):
    """The query attribute is set again on some path."""

    __tablename__ = "twice"
    id = Column(Integer, primary_key=True)


if Twice:
    Twice.query = plain_session.query_property()


modern_metadata = MetaData()


class Modern(DeclarativeBase):
    metadata = modern_metadata


Modern.query = plain_session.query_property()


class Stamp(Modern):
    __tablename__ = "stamp"
    id = Column(Integer, primary_key=True)

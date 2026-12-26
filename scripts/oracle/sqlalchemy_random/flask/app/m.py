from flask_sqlalchemy import SQLAlchemy
from flask_sqlalchemy.query import Query
from sqlalchemy import func, select
from sqlalchemy.ext.hybrid import hybrid_property
from sqlalchemy.orm import column_property, declared_attr, scoped_session, sessionmaker, declarative_base

db = SQLAlchemy()


class Base0(db.Model):
    __abstract__ = True
    id = db.Column(db.Integer, primary_key=True)

    @classmethod
    def everything(cls):
        return cls.query.all()


class MyQuery(Query):
    def all(self):
        return self.join(Item, Item.owner_id == User.id).with_entities(User.id).all()


class QMixin:
    query_class = MyQuery


class User(Base0):
    __tablename__ = "users"
    name = db.Column(db.String(20))
    items = db.relationship("Item", back_populates="owner", lazy="dynamic")

    @classmethod
    def first_one(cls):
        return cls.query.first()

    @classmethod
    def get_by(cls, n):
        return db.session.query(cls).filter(cls.name == n).all()

    @classmethod
    def sel(cls, n):
        return db.session.execute(select(cls)).all()

    @staticmethod
    def stat():
        return User.query.all()

    def mine(self):
        return self.items.filter(Item.id > 0).all()

    def selfq(self):
        return self.query.all()

    @hybrid_property
    def total(self):
        return 1

    @total.expression
    def total(cls):
        return select(func.count(Item.id)).scalar_subquery()


class Item(Base0):
    __tablename__ = "items"
    owner_id = db.Column(db.Integer, db.ForeignKey("users.id"))
    title = db.Column(db.String(20))
    owner = db.relationship("User", back_populates="items")
    notes = db.relationship("Note", lazy="selectin")


class Note(Base0):
    __tablename__ = "notes"
    item_id = db.Column(db.Integer, db.ForeignKey("items.id"))
    item = db.relationship("Item", overlaps="notes")


class Special(QMixin, Base0):
    __tablename__ = "special"
    x = db.Column(db.Integer)


class Late(Base0):
    __tablename__ = "late"
    x = db.Column(db.Integer)


Late.query_class = MyQuery


class Prop(Base0):
    __tablename__ = "props"
    n = column_property(select(func.count(Note.id)).scalar_subquery())


class Hidden(Base0):
    __tablename__ = "hidden"
    gone = db.Column(db.Integer)

    class query:
        @staticmethod
        def all():
            return []


class Animal(Base0):
    __tablename__ = "animals"
    kind = db.Column(db.String(20))
    __mapper_args__ = {"polymorphic_on": kind, "polymorphic_identity": "a", "with_polymorphic": "*"}


class Dog(Animal):
    __tablename__ = "dogs"
    id = db.Column(db.Integer, db.ForeignKey("animals.id"), primary_key=True)
    bark = db.Column(db.Integer)
    __mapper_args__ = {"polymorphic_identity": "d"}


class Cat(Animal):
    __mapper_args__ = {"polymorphic_identity": "c"}


engine_session = scoped_session(sessionmaker())
Plain = declarative_base()
Plain.query = engine_session.query_property()


class Gizmo(Plain):
    __tablename__ = "gizmos"
    id = db.Column(db.Integer, primary_key=True)

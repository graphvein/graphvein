"""Flask-SQLAlchemy models of the legacy query sites (row CT-P6)."""
from flask_sqlalchemy import SQLAlchemy
from flask_sqlalchemy.query import Query

lib = SQLAlchemy()


class Shop(lib.Model):
    id = lib.Column(lib.Integer, primary_key=True)
    name = lib.Column(lib.String(20), nullable=False)
    products = lib.relationship("Product", back_populates="shop")

    @classmethod
    def by_name(cls, name):
        return cls.query.filter(cls.name == name).first()

    @classmethod
    def with_products(cls):
        return cls.query.filter(cls.products.any()).all()


class Product(lib.Model):
    id = lib.Column(lib.Integer, primary_key=True)
    shop_id = lib.Column(lib.Integer, lib.ForeignKey("shop.id"))
    price = lib.Column(lib.Integer)
    shop = lib.relationship("Shop", back_populates="products")


class Label(lib.Model):
    id = lib.Column(lib.Integer, primary_key=True)
    product_id = lib.Column(lib.Integer, lib.ForeignKey("product.id"))
    product = lib.relationship("Product", lazy="joined")


class Searchable(Query):
    def cheap(self):
        return self.join(Label, Label.product_id == Offer.product_id)


class Offer(lib.Model):
    query_class = Searchable
    id = lib.Column(lib.Integer, primary_key=True)
    product_id = lib.Column(lib.Integer, lib.ForeignKey("product.id"))


class Ticket(lib.Model):
    id = lib.Column(lib.Integer, primary_key=True)
    query = lib.Column(lib.String(5))


class Animal(lib.Model):
    id = lib.Column(lib.Integer, primary_key=True)

    @classmethod
    def everyone(cls):
        return cls.query.all()


class Dog(Animal):
    id = lib.Column(lib.Integer, lib.ForeignKey("animal.id"), primary_key=True)

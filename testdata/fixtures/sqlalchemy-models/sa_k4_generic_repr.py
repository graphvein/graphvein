"""SA-K4: an audited class decorator (sqlalchemy_utils.generic_repr) that
sets only __repr__. SQLAlchemy-Utils 0.42.1 does not import under
SQLAlchemy 2.1 (SA-P1 there)."""
from flask_sqlalchemy import SQLAlchemy
from sqlalchemy_utils import generic_repr
from sqlalchemy_utils.models import generic_repr as models_repr

db = SQLAlchemy()


@generic_repr("id", "email")
class Person(db.Model):
    id = db.Column(db.Integer, primary_key=True)
    email = db.Column(db.String(120), nullable=False, unique=True)


@models_repr
class Note(db.Model):
    id = db.Column(db.Integer, primary_key=True)
    body = db.Column(db.Text)
    person_id = db.Column(db.Integer, db.ForeignKey("person.id"))

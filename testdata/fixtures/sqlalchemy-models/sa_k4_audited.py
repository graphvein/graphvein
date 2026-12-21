"""SA-K4: an audited external mixin (flask_login.UserMixin) that adds no
column and shadows a column a later mixin defines."""
from flask_login import UserMixin
from flask_sqlalchemy import SQLAlchemy

db = SQLAlchemy()


class Flags:
    is_active = db.Column(db.Boolean)
    karma = db.Column(db.Integer, nullable=False)


class Member(UserMixin, Flags, db.Model):
    id = db.Column(db.Integer, primary_key=True)
    email = db.Column(db.String(120), nullable=False, unique=True)


class Visitor(Flags, UserMixin, db.Model):
    id = db.Column(db.Integer, primary_key=True)

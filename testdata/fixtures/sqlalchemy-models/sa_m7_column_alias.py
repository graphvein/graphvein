"""SA-M7: functools.partial aliases of Column at module level (Flask-SQLAlchemy)."""
import functools
from functools import partial

import sqlalchemy as sa
from flask_sqlalchemy import SQLAlchemy

db = SQLAlchemy()

Column = functools.partial(db.Column, nullable=False)
Key = partial(sa.Column, primary_key=True)
Typed = functools.partial(db.Column, db.Integer)


class Account(db.Model):
    id = Key(sa.Integer)
    name = Column(db.String(40))
    note = Column(db.Text, nullable=True)
    code = Column(db.String(8), unique=True)
    owner_id = Column(db.Integer, db.ForeignKey("account.id"), nullable=True)


class Tag(db.Model):
    id = db.Column(db.Integer, primary_key=True)
    label = Column("title", db.String(10), index=True)


class Positional(db.Model):
    id = db.Column(db.Integer, primary_key=True)
    count = Typed()

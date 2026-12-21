"""SA-P1 (F17): a functools.partial alias bound after the class that calls
it (NameError when the class body runs)."""
from functools import partial

from sqlalchemy import Column, Integer
from sqlalchemy.orm import DeclarativeBase


class Base(DeclarativeBase):
    pass


class A(Base):
    __tablename__ = "a"
    id = Column(Integer, primary_key=True)
    x = NN(Integer)


NN = partial(Column, nullable=False)

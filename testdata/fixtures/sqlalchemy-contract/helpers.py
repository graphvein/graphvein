"""Repository helpers the rows do not read."""
from sqlalchemy import Column, Integer
from sqlalchemy.orm import mapped_column

MARK = mapped_column(index=True)


def make_column():
    return Column(Integer)


def tag_class(cls):
    return cls

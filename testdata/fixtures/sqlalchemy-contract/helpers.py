"""Repository helpers the rows do not read."""
from sqlalchemy import Column, Integer


def make_column():
    return Column(Integer)


def tag_class(cls):
    return cls

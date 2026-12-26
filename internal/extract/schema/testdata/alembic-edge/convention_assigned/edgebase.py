from sqlalchemy.orm import DeclarativeBase


class Base(DeclarativeBase):
    pass


NAMES = {"ix": "ix_%(table_name)s_%(constraint_name)s"}
Base.metadata.naming_convention = NAMES
metadata = Base.metadata

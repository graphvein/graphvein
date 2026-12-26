from sqlalchemy import MetaData

metadata = MetaData(naming_convention={"ix": "ix_%(constraint_name)s"})

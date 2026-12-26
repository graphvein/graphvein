from sqlalchemy import MetaData

metadata = MetaData(naming_convention={"uq": "uq_%(constraint_name)s"})

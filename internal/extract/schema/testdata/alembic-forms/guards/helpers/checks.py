import sqlalchemy as sa


def table_exists(name, conn):
    return sa.inspect(conn).has_table(name)


def index_exists(table_name, index_name, conn):
    inspector = sa.inspect(conn)
    return index_name in [index["name"] for index in inspector.get_indexes(table_name)]


def table_exists_default(name, conn=None):
    inspector = sa.inspect(conn)
    return name in inspector.get_table_names()


def table_exists_engine(name, url):
    inspector = sa.inspect(sa.create_engine(url))
    return name in inspector.get_table_names()

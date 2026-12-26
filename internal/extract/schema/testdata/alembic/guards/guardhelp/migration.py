import sqlalchemy as sa


def table_exists(name, conn):
    """Check if a table exists."""
    inspector = sa.inspect(conn)
    return name in inspector.get_table_names()


def column_exists(table_name, column_name, conn):
    """Check if a column exists in a table."""
    inspector = sa.inspect(conn)
    return column_name in [column["name"] for column in inspector.get_columns(table_name)]


def has_table_inline(conn, name):
    return sa.inspect(conn).has_table(name)


def index_exists(table_name, index_name, conn):
    inspector = sa.inspect(conn)
    return index_name in [index["name"] for index in inspector.get_indexes(table_name)]

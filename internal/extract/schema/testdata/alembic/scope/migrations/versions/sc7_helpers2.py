"""a helper called with op.f and constants, a loop over a tuple constant
inside an undecided block, SQL bound to a local, a literal DROP INDEX of a
name the set created (AL-C7, AL-K4)

Revision ID: sc7
Revises: sc5
"""
from alembic import op
import sqlalchemy as sa

revision = "sc7"
down_revision = "sc5"
branch_labels = None
depends_on = None

SUFFIX = "_y"
NAME = f"ix_b{SUFFIX}"
PAIRS = (("d", "id"), ("e", "id"))


def _rebuild(name, table, *, unique):
    op.drop_index(name, table_name=table)
    op.create_index(name, table, ["y"], unique=unique)
    op.execute(sa.text(f"UPDATE {table} SET y = y"))


def upgrade():
    _rebuild(op.f(NAME), "b", unique=False)
    count = op.get_bind().execute(sa.text("SELECT COUNT(*) FROM a")).scalar()
    if count is not None:
        for table, column in PAIRS:
            op.create_index(f"ix_{table}_{column}_2", table, [column])
    query = sa.text("UPDATE a SET x = 1 WHERE x IS NULL")
    op.get_bind().execute(query)
    op.execute("DROP INDEX ix_c_id")


def downgrade():
    pass

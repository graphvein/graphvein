"""functions without a table literal: SQLAlchemy func, a query given as text, SELECT INTO"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    t = sa.table("other", sa.column("id", sa.Integer()))
    op.execute(t.update().values(id=sa.func.edge_touch(t.c.id)))


def downgrade():
    pass

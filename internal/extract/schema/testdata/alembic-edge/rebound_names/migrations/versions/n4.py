"""a loop target rebound in upgrade(), and a constant hidden by an import alias"""
from alembic import op
import sqlalchemy as sa

revision = "n4"
down_revision = 'n3'
branch_labels = None
depends_on = None


T = "module_name"


def upgrade():
    for t in ("l_one", "l_two"):
        t = t + "_x"
        op.create_table(t, sa.Column("id", sa.Integer(), primary_key=True))


def downgrade():
    pass

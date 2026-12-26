"""upgrade is assigned after its def"""
from alembic import op
import sqlalchemy as sa

revision = "r1"
down_revision = 'r0'
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("t_wrong", sa.Column("id", sa.Integer(), primary_key=True))


def real():
    op.create_table("t_real", sa.Column("id", sa.Integer(), primary_key=True))


upgrade = real


def downgrade():
    pass

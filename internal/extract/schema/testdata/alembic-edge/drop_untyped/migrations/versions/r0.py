"""drop_constraint without type_ writes the name as it is"""
from alembic import op
import sqlalchemy as sa

revision = "r0"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("t", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("a", sa.Integer()), sa.Column("b", sa.Integer()), sa.UniqueConstraint("a", name="uq_x"), sa.UniqueConstraint("b", name="x"))
    op.drop_constraint("uq_x", "t")


def downgrade():
    pass

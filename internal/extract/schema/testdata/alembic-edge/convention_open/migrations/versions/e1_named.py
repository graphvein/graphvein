"""a target_metadata the pass cannot read: written names are unknown, op.f names are not"""
from alembic import op
import sqlalchemy as sa

revision = "e1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("users", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("email", sa.String(50)), sa.Column("n", sa.Integer()),
        sa.UniqueConstraint("email", name="email_key"), sa.UniqueConstraint("n", name=op.f("n_key")))
    op.create_index("ix_users_n", "users", ["n"])


def downgrade():
    pass

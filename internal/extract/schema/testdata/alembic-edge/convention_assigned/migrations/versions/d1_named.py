"""written names under a convention assigned to a base's metadata"""
from alembic import op
import sqlalchemy as sa

revision = "d1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("users", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("email", sa.String(50)), sa.UniqueConstraint("email", name="email_key"))
    op.create_index("ix_mail", "users", ["email"])


def downgrade():
    pass

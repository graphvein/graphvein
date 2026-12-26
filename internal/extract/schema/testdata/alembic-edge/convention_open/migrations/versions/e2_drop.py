"""a drop by the written name"""
from alembic import op
import sqlalchemy as sa

revision = "e2"
down_revision = 'e1'
branch_labels = None
depends_on = None


def upgrade():
    op.drop_index("ix_users_n", table_name="users")


def downgrade():
    pass

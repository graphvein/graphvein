from alembic import op
import sqlalchemy as sa

revision = "r4"
down_revision = "r3"
branch_labels = None
depends_on = None


def upgrade():
    op.create_index("ix_account_email", "account", ["email"])


def downgrade():
    pass

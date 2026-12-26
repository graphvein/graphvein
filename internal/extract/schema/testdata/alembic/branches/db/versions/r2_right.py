from alembic import op
import sqlalchemy as sa

revision = "r2"
down_revision = "r0"
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("audit", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("note", sa.Text()))


def downgrade():
    pass

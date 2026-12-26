from alembic import op
import sqlalchemy as sa

revision = "f1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("users", sa.Column("id", sa.Integer(), primary_key=True), sa.Column("name", sa.String(320), nullable=False))


def downgrade():
    op.drop_table("users")

"""a trigger on a function the set does not define, then bulk_insert (AL-O11, AL-O9)

Revision ID: tr1
Revises: 
"""
from alembic import op
import sqlalchemy as sa

revision = "tr1"
down_revision = None
branch_labels = None
depends_on = None


def upgrade():
    op.create_table("trigger_t", sa.Column("id", sa.Integer(), primary_key=True))
    op.execute("CREATE TRIGGER trigger_t_audit AFTER INSERT ON trigger_t FOR EACH ROW EXECUTE FUNCTION audit_row()")
    op.bulk_insert(sa.table("trigger_t", sa.column("id")), [{"id": 1}])

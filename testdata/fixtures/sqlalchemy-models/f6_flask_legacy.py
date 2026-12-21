"""F6: db.<Name> resolution and the legacy Column style (SA-K3, SA-M2)."""
from flask_sqlalchemy import SQLAlchemy

db = SQLAlchemy()


class Organization(db.Model):
    __tablename__ = "organizations"
    id = db.Column(db.Integer, primary_key=True)
    name = db.Column(db.String(255), nullable=False)
    slug = db.Column("org_slug", db.String(255), unique=True)
    settings = db.Column(db.Text)
    raw = db.Column(db.LargeBinary)
    members = db.relationship("Member", back_populates="org")


class Member(db.Model):
    __tablename__ = "members"
    id = db.Column(db.Integer, primary_key=True)
    org_id = db.Column(db.Integer, db.ForeignKey("organizations.id", ondelete="CASCADE"), nullable=False)
    email = db.Column(db.String(320), index=True)
    active = db.Column(db.Boolean, default=True, server_default="1")
    created = db.Column(db.DateTime(True), nullable=True)
    org = db.relationship("Organization", back_populates="members")

    __table_args__ = (db.Index("members_org_email", "org_id", "email", unique=True),)

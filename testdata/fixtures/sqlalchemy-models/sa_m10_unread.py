"""SA-M10: a column with a part the rows do not read."""
from sqlalchemy import Column, ForeignKey, Identity, Index, Integer, String, UniqueConstraint
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column

KINDS = {"key": (Integer, {}), "label": (String(9), {"index": True})}
NAMES = {"owner": "legacy_owner", "backup": "legacy_backup"}
EXTRA = {"unique": True}


def key_type(name):
    return KINDS[name][0]


def key_column(name):
    kind, kwargs = KINDS[name]
    return Column(kind, primary_key=True, **kwargs)


def label_column(name):
    kind, kwargs = KINDS["label"]
    return Column(name, kind, nullable=False, **kwargs)


def old_name(name):
    return NAMES[name]


class Base(DeclarativeBase):
    pass


class Team(Base):
    __tablename__ = "m10_team"

    id = key_column("key")
    label = label_column("team_label")


class Member(Base):
    __tablename__ = "m10_member"
    __table_args__ = (
        UniqueConstraint("team_id", "slot", name="uq_m10_member"),
        Index("ix_m10_member_team", "team_id"),
    )

    id: Mapped[int] = mapped_column(primary_key=True)
    team_id = Column(key_type("key"), ForeignKey("m10_team.id"), nullable=False)
    lead_id = Column(key_type("key"), ForeignKey("m10_team.id"))
    slot: Mapped[int] = mapped_column(**EXTRA)
    owner = Column(old_name("owner"), Integer)
    backup = Column(old_name("backup"), ForeignKey("m10_team.id"))
    number = Column(Integer, Identity())
    code: Mapped[str] = mapped_column(String(4), **EXTRA)

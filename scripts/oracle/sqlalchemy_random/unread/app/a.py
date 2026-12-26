from typing import Annotated, Any, Optional
import uuid
import sqlalchemy as sa
from sqlalchemy import Column, ForeignKey, ForeignKeyConstraint, Index, Integer, MetaData, PrimaryKeyConstraint, String, Table, UniqueConstraint
from sqlalchemy.orm import DeclarativeBase, Mapped, MappedAsDataclass, declared_attr, mapped_column, registry

NAMES = {"a": "zz_a", "b": "zz_b"}
def nm(k): return NAMES[k]
def kt(k): return {"i": Integer, "s": String(4)}[k]

class Base(DeclarativeBase):
    pass

def h_default(length=20, null=True):
    return Column(String(length), nullable=null)

class P(Base):
    __tablename__ = "p"
    id = Column(Integer, primary_key=True)
    a = h_default(**{"null": False})
    b = h_default(*[7])

class Q(Base):
    __tablename__ = "q"
    id = Column(kt("i"), primary_key=True)
    a = Column(nm("a"), ForeignKey("p.id"))
    zz_a = Column("a", Integer)
    __table_args__ = (UniqueConstraint("a"),)

class R1(Base):
    __tablename__ = "r1"
    id = Column(kt("i"), primary_key=True)
    a = Column(nm("a"), ForeignKey("p.id"))
    __table_args__ = (Index("ix_r1", "zz_a"),)

class Mixin:
    owner_id = Column(kt("i"))
    __table_args__ = (UniqueConstraint("owner_id"),)

class S1(Mixin, Base):
    __tablename__ = "s1"
    id = Column(Integer, primary_key=True)

class S2(Mixin, Base):
    __tablename__ = "s2"
    id = Column(Integer, primary_key=True)
    owner_id = Column(kt("i"), ForeignKey("p.id"))

class S3(Mixin, Base):
    __tablename__ = "s3"
    id = Column(Integer, primary_key=True)
    __table_args__ = {"info": {}}

# single table inheritance
class Emp(Base):
    __tablename__ = "emp"
    id = Column(Integer, primary_key=True)
    kind = h_default(5, False)
    __mapper_args__ = {"polymorphic_on": kind, "polymorphic_identity": "e"}

class Mgr(Emp):
    bonus = h_default(6)
    lvl: Mapped[Optional[Annotated[int, mapped_column(index=True)]]]
    __mapper_args__ = {"polymorphic_identity": "m"}

pk = Annotated[int, mapped_column(primary_key=True)]
upk = Annotated[uuid.UUID, mapped_column(primary_key=True, default=uuid.uuid4)]
class J1(Base):
    __tablename__ = "j1"
    a: Mapped[pk] = mapped_column(ForeignKey("p.id"))
    b: Mapped[upk]
    __table_args__ = (PrimaryKeyConstraint("a", "b"),)

class J2(Base):
    __tablename__ = "j2"
    id: Mapped[upk]
    j_a: Mapped[int]
    j_b: Mapped[uuid.UUID]
    __table_args__ = (ForeignKeyConstraint(["j_a", "j_b"], ["j1.a", "j1.b"]),)

t = Table("tt", Base.metadata, Column("id", Integer, primary_key=True), h_default(3), Column(kt("i"), key="zk", name="nk")) if False else None

class K(Base):
    __tablename__ = "kk"
    id = Column(Integer, primary_key=True)
    x = Column("y", kt("s"), unique=True)
    z = Column(String(3), key="zkey")
    __table_args__ = (Index("ixk", "zkey", "y"),)

class L(Base):
    __tablename__ = "ll"
    id = Column(Integer, primary_key=True)
    x = Column(kt("s"), key="xk", index=True)
    r = Column(kt("i"), ForeignKey("kk.id", ondelete="CASCADE"), index=True, nullable=False, default=3)
    b = Column(sa.Enum("a", "b", name="ee"))
    __table_args__ = (Index("ixl", "xk"),)

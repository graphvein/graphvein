import datetime
import enum
import functools
from decimal import Decimal
from typing import Annotated, Any, List, Literal, NewType, Optional, Union, TYPE_CHECKING
from uuid import UUID

import sqlalchemy as sa
from sqlalchemy import JSON, BigInteger, CheckConstraint, Column, Computed, DateTime, Enum, FetchedValue, ForeignKey, Identity, Index, Integer, MetaData, Numeric, Sequence, String, Table, Text, UniqueConstraint, func, text
from sqlalchemy.ext.mutable import MutableDict, MutableList
from sqlalchemy.orm import DeclarativeBase, Mapped, column_property, declarative_mixin, declared_attr, deferred, mapped_column, relationship

from app import shared
from app.shared import condalias, make, name20, pk as mypk

str50 = Annotated[str, 50]
str30 = Annotated[str, 30]
num = Annotated[Decimal, 12]
Money = NewType("Money", Decimal)
Slug = NewType("Slug", str)
timestamp = Annotated[datetime.datetime, mapped_column(server_default=func.CURRENT_TIMESTAMP(), nullable=False)]
opt_ts = Optional[timestamp]
Lit = Literal["aa", "bbbb"]
UnionJ = Union[dict[str, Any], None]


class Base(DeclarativeBase):
    type_annotation_map = {str50: String(50), num: Numeric(12, 4), Slug: String(33), Lit: Enum("aa", "bbbb", native_enum=False)}


class A1(Base):
    __tablename__ = "a1"
    id: Mapped[mypk]
    s50: Mapped[str50]
    s30: Mapped[str30]
    n: Mapped[num]
    slug: Mapped[Slug]
    slug_o: Mapped[Optional[Slug]]
    ts: Mapped[timestamp]
    ots: Mapped[opt_ts]
    s50o: Mapped[str50 | None]
    s50c: Mapped[str50] = mapped_column(index=True)
    lit: Mapped[Lit]
    qual: Mapped[shared.pk] = mapped_column(primary_key=False)
    redefined: Mapped[name20]
    cond: Mapped[condalias]


class Base2(DeclarativeBase):
    pass


class St(enum.Enum):
    one = "1"
    three = "3"


stat = Annotated[St, mapped_column(default=St.one)]
shadow = Annotated[str, mapped_column(String(3))]
fkalias = Annotated[int, mapped_column(ForeignKey("b1.id"))]
fkname = Annotated[int, mapped_column("weird", ForeignKey("b1.id", ondelete="CASCADE"), index=True)]
pkopt = Annotated[Optional[int], mapped_column(primary_key=True)]
nn = Annotated[str, mapped_column(nullable=False)]
nested = Annotated[shadow, "doc"]
type_kw = Annotated[str, mapped_column(type_=Text)]
sd = Annotated[bool, mapped_column(server_default=text("false"), default=False)]
twomc = Annotated[int, mapped_column(index=True), mapped_column(unique=True)]


class B1(Base2):
    __tablename__ = "b1"
    id: Mapped[int] = mapped_column(BigInteger, primary_key=True)


class B2(Base2):
    __tablename__ = "b2"
    id: Mapped[pkopt]
    st: Mapped[stat]
    st_o: Mapped[stat | None]
    fk: Mapped[fkalias]
    fk_o: Mapped[Optional[fkalias]]
    fk_n: Mapped[fkname]
    fk_n2: Mapped[fkname] = mapped_column("other", index=False)
    nn1: Mapped[Optional[nn]]
    nn2: Mapped[nn] = mapped_column(nullable=True)
    tk: Mapped[type_kw]
    tk2: Mapped[type_kw] = mapped_column(String(4))
    sd1: Mapped[sd]
    two: Mapped[twomc]
    explicit_null: Mapped[int] = mapped_column(nullable=True)
    key2: Mapped[shadow] = mapped_column(primary_key=True)


# helpers
def h_default(length=20, null=True):
    return Column(String(length), nullable=null)

def h_fk(target="b1.id", **kw):
    return Column(Integer, ForeignKey(target), **kw)

def h_local():
    kind = String(7)
    return Column(kind, index=True)

def h_rebind(length=20):
    length = length + 1
    return Column(String(length))

def h_two(flag=False):
    if flag:
        return Column(Integer)
    return Column(String(3), nullable=False)

def deco(f):
    def inner(*a, **k):
        c = f(*a, **k)
        c.nullable = False
        return c
    return inner

@deco
def h_deco():
    return Column(String(3))

def h_name(name, kind=Integer):
    return Column(name, kind)

def h_kwname(n):
    return Column(String(5), name=n)

def h_nested(n):
    return h_default(n)

def h_mutates():
    opts = {"nullable": False}
    return Column(String(3), **opts)

def h_argsfwd(*args, **kwargs):
    return Column(*args, **kwargs)

def h_first(first, *rest):
    return Column(String(8), *rest, nullable=first)

def h_global():
    global G
    G = 3
    return Column(String(G))

def h_kwonly(*, idx):
    return Column(String(2), index=idx)

def h_bool(unique=not True):
    return Column(String(2), unique=unique)

def h_posfk(t, od):
    return Column(ForeignKey(t, ondelete=od))

def h_inner():
    def f():
        return 3
    return Column(String(f()))

def h_server(v="x"):
    return Column(String(4), server_default=v)

def h_none(name=None):
    return Column(name, String(9))

def h_partial_unique(n, uniq=False, **kw):
    return Column(n, String(12), unique=uniq, **kw)

Req = functools.partial(Column, nullable=False)

def h_alias(n=3, null=False):
    return Req(String(n), nullable=null)

def h_shadow(String):
    return Column(String)


class C1(Base2):
    __tablename__ = "c1"
    id = Column(Integer, primary_key=True)
    a = h_default()
    b = h_default(5, False)
    c = h_default(null=False)
    d = h_fk()
    d2 = h_fk(nullable=False)
    d3 = h_fk("b1.id", index=True)
    e = h_local()
    f = h_rebind()
    i = h_name("named_i")
    j = h_name(name="named_j", kind=String)
    k = h_kwname("named_k")
    m = h_mutates()
    o = h_first(False)
    o2 = h_first(False, ForeignKey("b1.id"))
    q = h_kwonly(idx=True)
    r = h_bool()
    s = h_posfk("b1.id", "SET NULL")
    s2 = h_posfk("b1.id", od=None)
    t = h_inner()
    u = h_server()
    u2 = h_server(None)
    v = h_none()
    w = h_none("named_w")
    x = h_partial_unique("named_x", True)
    x2 = h_partial_unique("named_x2", nullable=False)
    y = h_alias()
    y2 = h_alias(4, True)
    z = h_shadow(Text)
    sh = make()
    sh2 = make(null=False)
    sh3 = shared.make(7)


class C2(Base2):
    __tablename__ = "c2"
    id = Column(Integer, primary_key=True)
    g = h_two()


class C3(Base2):
    __tablename__ = "c3"
    id = Column(Integer, primary_key=True)
    h = h_deco()


class C4(Base2):
    __tablename__ = "c4"
    id = Column(Integer, primary_key=True)
    l = h_nested(4)


class C5(Base2):
    __tablename__ = "c5"
    id = Column(Integer, primary_key=True)
    n = h_argsfwd("named_n", String(3), nullable=False)
    n2 = h_argsfwd(String(3), index=True)
    p = h_global()


def anykind(x):
    return {"a": Integer, "b": "real_b", "c": "real_c"}[x]

OPTS = {"name": "optname", "nullable": False}
OPTK = {"key": "zz"}


class D1(Base2):
    __tablename__ = "d1"
    __table_args__ = (Index("ix_d1", "a", "pcol"), UniqueConstraint("a", "ident"))
    id = Column(Integer, primary_key=True)
    a = Column(anykind("a"), index=True)
    b = Column(anykind("b"), Integer)
    c = Column(anykind("c"), ForeignKey("b1.id"))
    o = Column(Integer, **OPTS)
    k = Column(Integer, **OPTK)
    pcol = Column(anykind("a"), ForeignKey("b1.id"), nullable=False, unique=True)
    ident = Column(Integer, Identity(), CheckConstraint("ident > 0"))
    comp = Column(Integer, Computed("id + 1"))
    md = Column(MutableDict.as_mutable(JSON))
    ml = Column(MutableList.as_mutable(sa.Text()), default=list)
    dd = deferred(Column(Text))
    cp = column_property(Column("cpname", String(3)))


class Mix:
    created = h_default(9, False)
    alias: Mapped[shadow]
    pkm: Mapped[mypk]

    @declared_attr
    def owner(cls):
        return Column(ForeignKey("b1.id"))


class Abs(Mix, Base2):
    __abstract__ = True
    extra: Mapped[Optional[nn]]


class E1(Abs):
    __tablename__ = "e1"
    alias: Mapped[shadow] = mapped_column(String(99))


class E2(Abs):
    __tablename__ = "e2"
    created = None
    more: Mapped[List[int]] = mapped_column(JSON)


shadow2 = Annotated[str, mapped_column(String(44))]
class F1(Base2):
    __tablename__ = "f1"
    shadow2 = Annotated[int, mapped_column(BigInteger, index=True)]
    id: Mapped[int] = mapped_column(primary_key=True)
    z: Mapped[shadow2]


if TYPE_CHECKING:
    Weird = str
else:
    Weird = Annotated[str, mapped_column(String(77), unique=True)]


class G1(Base2):
    __tablename__ = "g1"
    id: Mapped[int] = mapped_column(primary_key=True)
    w: Mapped[Weird]
    w2: Mapped[Weird] = mapped_column(String(3))
    w3: Mapped["shadow"]
    w4: Mapped["Optional[shadow]"]
    w5: Mapped[Annotated[Optional[str], mapped_column(String(6))]]
    w6: Mapped[Annotated[int, 3]] = mapped_column()


Late = Annotated[str, mapped_column(String(8))]
class H1(Base2):
    __tablename__ = "h1"
    id: Mapped[int] = mapped_column(primary_key=True)
    a: Mapped[Late]
Late = Annotated[str, mapped_column(String(9), nullable=True)]
class H2(Base2):
    __tablename__ = "h2"
    id: Mapped[int] = mapped_column(primary_key=True)
    a: Mapped[Late]

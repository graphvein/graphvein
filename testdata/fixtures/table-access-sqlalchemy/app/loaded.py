"""Rows CT-P7 and CT-P8 over SQLAlchemy models: objects that a session or a
legacy query read.

Every function takes a session with one row per table (id 1) and is run by the
oracle (scripts/oracle/sql_tables_loaded.sh). A function whose name starts
with refused_ claims no write.
"""
from sqlalchemy import select, union_all
from sqlalchemy.orm import Session, aliased

from app.library import Product, Shop, lib
from app.models import Item, Manager, User


def query_first(session: Session):
    user = session.query(User).filter(User.id == 1).first()
    session.delete(user)
    session.commit()


def query_held(session: Session):
    query = session.query(User)
    query = query.filter_by(id=1)
    user = query.one()
    user.name = "other"
    session.add(user)
    session.commit()


def query_get(session: Session):
    user = session.query(User).get(1)
    session.delete(user)
    session.commit()


def query_loop(session: Session):
    for item in session.query(Item).order_by(Item.id).all():
        item.title = "other"
    session.commit()


def class_query(session: Session):
    shop = Shop.query.filter_by(name="x").one_or_none()
    shop.name = "other"
    lib.session.add(shop)
    lib.session.commit()


def class_query_get(session: Session):
    product = Product.query.get(1)
    lib.session.delete(product)
    lib.session.commit()


def class_query_404(session: Session):
    product = Product.query.first_or_404()
    lib.session.delete(product)
    lib.session.commit()


def unique_scalars(session: Session):
    user = session.execute(select(User)).unique().scalar_one()
    user.name = "other"
    session.flush()


def begin_block(session: Session):
    session.rollback()
    with session.begin():
        user = session.get(User, 1)
        user.name = "other"


def delete_manager(session: Session):
    # Both tables of the class lose a row; the parent's is a candidate.
    manager = session.get(Manager, 2)
    session.delete(manager)
    session.commit()


def refused_inherited_column(session: Session):
    # kind is in the parent's table: which table is written is not known.
    manager = session.get(Manager, 2)
    manager.kind = "other"
    session.add(manager)
    session.commit()


def refused_plain_attribute(session: Session):
    # An attribute that is no column sends nothing.
    user = session.get(User, 1)
    user.seen = True
    session.add(user)
    session.commit()


def refused_relationship(session: Session):
    # The key is in the other table.
    shop = lib.session.get(Shop, 1)
    shop.products = []
    lib.session.add(shop)
    lib.session.commit()


def refused_other_columns(session: Session):
    row = session.query(User).with_entities(User.id, User.name).first()
    try:
        session.delete(row)
    except Exception:
        pass


def refused_set_operation(session: Session):
    user = session.execute(union_all(select(User.id), select(Item.id))).scalar()
    try:
        session.delete(user)
    except Exception:
        pass


def refused_alias(session: Session):
    other = aliased(User)
    user = session.scalars(select(other)).first()
    session.delete(user)
    session.commit()


def refused_expunged(session: Session):
    user = session.get(User, 1)
    user.name = "other"
    session.expunge(user)
    session.commit()


def refused_generator(session: Session):
    def users() -> User:
        yield session.get(User, 1)

    user = users()
    try:
        session.delete(user)
    except Exception:
        pass

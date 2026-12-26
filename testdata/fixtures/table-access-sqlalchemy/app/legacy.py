"""Legacy query sites (row CT-P6): each function is one case, which the
oracle (scripts/oracle/sql_tables_legacy.py) runs and compares."""
from sqlalchemy import distinct, func, or_, text
from sqlalchemy.orm import Session, aliased, joinedload, load_only, scoped_session, sessionmaker

from app.library import Animal, Label, Offer, Product, Shop, Ticket, lib
from app.models import Item, Manager, User

Factory = sessionmaker()
Scoped = scoped_session(Factory)
module_session = Factory()
items = Item.__table__


def users_all(session: Session):
    return session.query(User).filter(User.name == "ada").order_by(User.id).all()


def user_names(session: Session):
    return session.query(User.id, User.name).distinct().first()


def user_and_item(session: Session):
    return session.query(User, Item.title).join(Item, Item.owner_id == User.id).all()


def outer_items(session: Session):
    return session.query(User).outerjoin(Item, Item.owner_id == User.id).one_or_none()


def from_items(session: Session):
    return session.query(func.count(User.id)).select_from(Item).join(User, Item.owner_id == User.id).scalar()


def distinct_owners(session: Session):
    return session.query(distinct(Item.owner_id)).all()


def items_only(session: Session):
    return session.query(User).with_entities(Item.id).all()


def aliased_users(session: Session):
    return session.query(aliased(User)).limit(3).all()


def implicit_items(session: Session):
    return session.query(User).filter(or_(User.id == Item.owner_id, User.name.in_(["a"]))).all()


def drop_users(session: Session):
    return session.query(User).filter(User.id == 5).delete()


def rename_users(session: Session, name):
    session.query(User).filter_by(id=1).update({User.name: name}, synchronize_session=False)


def managers_all(session: Session):
    return session.query(Manager).all()


def factory_users():
    return Factory().query(User).count()


def scoped_users():
    return Scoped.query(User).count()


def module_users():
    return module_session.query(User).get(1)


def named_users(db_session):
    return db_session.query(User).all()


def flask_products():
    return lib.session.query(Product).filter(Product.price > 1).all()


def shop_get(sid):
    return Shop.query.get(sid)


def shop_one():
    return Shop.query.filter(Shop.id == 1).one()


def shop_or_404():
    return Shop.query.get_or_404(1), Shop.query.first_or_404(), Shop.query.one_or_404()


def shop_page():
    return Shop.query.paginate(page=1, per_page=5)


def shops_unread():
    return Shop.query


def shops_looped():
    return [s.name for s in Shop.query]


def shops_loaded():
    return Shop.query.options(joinedload(Shop.products)).all()


def shops_partial():
    return Shop.query.options(load_only(Shop.id)).all()


def labels():
    return Label.query.all()


def label_ids():
    return Label.query.with_entities(Label.id).all()


def products_of(shop):
    return Product.query.filter(Product.shop == shop).all()


def products_joined():
    return Product.query.join(Product.shop).all()


def shops_union():
    return Shop.query.union(Shop.query.join(Product, Product.shop_id == Shop.id)).all()


def offers():
    return Offer.query.cheap().all()


def offer_count():
    return Offer.query.count()


def tickets():
    return Ticket.query


def animals():
    return Animal.query.count()


def held_delete():
    old = Product.query.filter(Product.price == 0)
    old.delete()


def held_read():
    cheap = Product.query.filter(Product.price < 9)
    return cheap.count()


def held_twice(flag):
    rows = Product.query.filter(Product.price == 1)
    if flag:
        rows = rows.filter(Product.id > 1)
    rows.delete()


def subquery_items(session: Session):
    owners = session.query(Item.owner_id).subquery()
    return session.query(User).filter(User.id.in_(owners.select())).all()


def conditions(session: Session, extra):
    return session.query(User).filter(extra).all()


def not_a_session(client):
    return client.query(User)


def raw_statement(session: Session):
    return session.query(User).from_statement(text("select id, name from users")).all()


def searched_delete():
    return Offer.query.cheap().delete()


def core_filter(session: Session):
    return session.query(User).filter(items.c.owner_id == User.id).all()

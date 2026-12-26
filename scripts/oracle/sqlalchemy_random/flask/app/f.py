from flask_sqlalchemy.query import Query
from sqlalchemy import func, desc, or_
from sqlalchemy.orm import contains_eager, joinedload

from app import m as models
from app.m import Animal, Cat, Dog, Gizmo, Hidden, Item, Late, Note, Prop, Special, User, db


def x_all(s): return User.query.all()
def x_module(s): return models.User.query.all()
def x_first_one(s): return User.first_one()
def x_item_selectin(s): return Item.query.all()
def x_item_count(s): return Item.query.count()
def x_late(s): return Late.query.first()
def x_hidden(s): return Hidden.query.all()
def x_special(s): return Special.query.count()
def x_prop(s): return Prop.query.all()
def x_prop_count(s): return Prop.query.count()
def x_total(s): return User.query.filter(User.total > 0).all()
def x_total_entity(s): return db.session.query(User.total).all()
def x_animal(s): return Animal.query.all()
def x_dog(s): return Dog.query.all()
def x_dog_del(s): return Dog.query.filter(Dog.id == 9).delete()
def x_cat(s): return Cat.query.all()
def x_cat_del(s): return Cat.query.delete()
def x_gizmo(s): return Gizmo.query.all()
def x_join_str(s): return User.query.join(Item).filter(Item.title == "x").all()
def x_join_rel(s): return User.query.join(User.items).all()
def x_join_note(s): return Item.query.outerjoin(Item.notes).all()
def x_paginate(s): return db.paginate(User.query) if False else User.query.paginate(page=1, per_page=2, error_out=False).items
def x_held(s):
    q = User.query
    q = q.join(Item)
    return q.all()
def x_held_arg(s, q=None):
    q = User.query.filter(User.id > 0)
    if s is not None:
        q = q.join(Item, Item.owner_id == User.id).join(Note)
    return q.order_by(User.id).all()
def x_with_entities_two(s):
    return db.session.query(User, Late).join(Item, Item.owner_id == User.id).with_entities(Item.id).all()
def x_sf_we(s):
    return User.query.select_from(Item).join(Note).with_entities(Item.id).all()
def x_desc(s): return User.query.order_by(desc(User.name)).limit(1).all()
def x_or(s): return User.query.filter(or_(User.name == "x", User.items.any())).all()
def x_dynamic(s):
    u = User.query.first()
    return u.items.all()
def x_dynamic2(s):
    u = User.query.first()
    return u.items.filter(Item.title == "x").count()
def x_get_note(s): return Item.query.get(1).notes
def x_del(s): return User.query.filter_by(name="zz").delete()
def x_upd(s): return User.query.filter(User.id.in_([5])).update({"name": "b"}, synchronize_session=False)
def x_upd_rel(s): return Item.query.filter(Item.owner.has(name="q")).update({"title": "b"}, synchronize_session=False)
def x_loop(s): return [u.id for u in User.query.filter(User.id > 0)]
def x_exists(s): return db.session.query(User.query.filter(User.id == 1).exists()).scalar()
def x_in_sub(s): return User.query.filter(User.id.in_(db.session.query(Item.owner_id))).all()
def x_union(s): return User.query.with_entities(User.id).union(Item.query.with_entities(Item.id)).all()
def x_sess_attr(s):
    session = db.session
    return session.query(User).all()
def x_db_session_call(s): return db.session().query(User).all()
def x_getattr(s): return getattr(User, "query").all()
def x_subclass(s): return Animal.everything()
def x_custom_ctor(s): return Query(User, session=db.session()).all()
def x_total_order(s): return User.query.order_by(User.total.desc()).all()
def x_loader(s): return User.query.join(Item).options(contains_eager(User.items)) if False else None
def x_note_load(s): return Note.query.options(joinedload(Note.item)).all()
def x_walrus(s):
    if (q := User.query.filter(User.id > 0)):
        return q.join(Item).all()
def x_ret(s): return x_build().join(Item).all()
def x_build(): return User.query

from sqlalchemy import func, select, true, false, literal, extract, tuple_, case, type_coerce, nullslast, asc, over, and_
from sqlalchemy.orm import Bundle, aliased, lazyload, undefer, raiseload, selectinload
from app.m import Animal, Dog, Item, Late, Note, Prop, User, db
import app.m as mm


def x_param(s, User=Item): return User.query.all()
def x_for(s):
    out = []
    for User in (Item, Late): out += User.query.all()
    return out
def x_compr(s): return [User.query.all() for User in (Item, Late)]
def x_lambda(s): return (lambda User: User.query.all())(Item)
def x_local_cond(s):
    M = User
    if s is not None: M = Item
    return M.query.all()
def x_local_alias(s):
    M = Item
    return M.query.all()
def x_cond_import(s):
    try:
        from app.m import Late as User
    except ImportError:
        User = None
    return User.query.all()
def x_with(s):
    with db.session.no_autoflush:
        return User.query.filter(User.id == 1).all()
def x_loadopts(s): return Item.query.options(lazyload(Item.notes)).all()
def x_loadopts2(s): return Item.query.options(raiseload("*")).all()
def x_loadopts3(s): return Item.query.options(selectinload(Item.owner)).all()
def x_true(s): return User.query.filter(true()).all()
def x_case(s): return db.session.query(case((Item.id > 1, 1), else_=0)).all()
def x_bundle(s): return db.session.query(Bundle("b", User.id, Item.id)).all()
def x_over(s): return db.session.query(func.row_number().over(order_by=User.id)).all()
def x_label2(s): return db.session.query(func.count(User.id).label("n")).all()
def x_fnfilter(s): return db.session.query(func.count(User.id).filter(Item.id > 0)).all()
def x_cast(s): return db.session.query(func.coalesce(User.name, Item.title)).all()
def x_cast2(s): return db.session.query(func.count(User.id), Item.id).group_by(Item.id).all()
def x_fnkw(s): return db.session.query(func.max(User.id, type_=db.Integer)).all()
def x_fnsub(s): return db.session.query(func.coalesce(select(func.max(Item.id)).scalar_subquery(), User.id)).all()
def x_join3(s): return User.query.join(Item, User.id == Item.owner_id).join(Note, Note.item_id == Item.id).with_entities(Note.id, func.count(User.id)).group_by(Note.id).all()
def x_join_tuple(s): return User.query.join(Item.__table__, Item.owner_id == User.id).all()
def x_corr(s): return User.query.filter(db.session.query(Item).filter(Item.owner_id == User.id).exists()).all()
def x_corr2(s): return User.query.filter(~Item.query.filter(Item.owner_id == User.id).exists()).count()
def x_order_none(s): return User.query.order_by(None).all()
def x_fby_join(s): return User.query.join(Item).filter_by(title="x").all()
def x_fby_rel(s): return Item.query.filter_by(owner=User.query.first()).all()
def x_getitem(s): return User.query.order_by(User.id)[0:2]
def x_del_all(s): return Late.query.delete()
def x_upd_dict(s): return Late.query.update({Late.x: Late.x + 1})
def x_upd_other(s): return Late.query.update({Late.x: db.session.query(func.max(Item.id)).scalar_subquery()}, synchronize_session=False)
def x_del_sub(s): return Late.query.filter(Late.id.in_(db.session.query(Item.id))).delete(synchronize_session=False)
def x_del_sub2(s):
    sub = db.session.query(Item.id).filter(Item.id > 5)
    return Late.query.filter(Late.id.in_(sub)).delete(synchronize_session=False)
def x_held_del(s):
    q = Late.query
    q = q.filter(Late.x > 7)
    return q.delete()
def x_held_upd(s):
    q = Late.query.filter(Late.x > 7)
    return q.filter(Late.id == 3).update({"x": 1})
def x_sess2(s): return db.session.query(mm.User).filter(mm.User.name == "x").first()
def x_scalar(s): return db.session.query(User.name).filter(User.id == 1).scalar()
def x_exec(s): return db.session.execute(User.query.statement).all()
def x_iter(s): return [x for x, in db.session.query(User.name)]
def x_subject(s): return db.session.query(User).populate_existing().with_for_update().get(1)
def x_corr_attr(s): return User.query.filter(User.items == None).all() if False else None
def x_m2o_none(s): return Item.query.filter(Item.owner == None).all()
def x_m2o_ne(s):
    u = User.query.first()
    return Item.query.filter(Item.owner != u).all()
def x_animal_count(s): return Animal.query.count()
def x_animal_id(s): return db.session.query(Animal.id).all()
def x_dog_animal(s): return db.session.query(Animal).join(Dog, Dog.id == Animal.id).all()
def x_dog_upd(s): return Dog.query.update({"bark": 1}, synchronize_session=False)
def x_dog_cols(s): return db.session.query(Dog.bark, Dog.kind).all()

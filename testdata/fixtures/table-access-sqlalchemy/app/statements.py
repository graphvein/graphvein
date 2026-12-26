"""Statements and what later code does with them (rows CT-P1, CT-P2, CT-P3
and CT-P6): each function is one case, which the oracle
(scripts/oracle/sql_tables_legacy.py) runs and compares."""
from sqlalchemy import delete, exists, func, literal_column, select, text, update
from sqlalchemy.orm import Session, aliased, joinedload, load_only, selectinload

from app.library import Shop, lib
from app.loads import Box, Hammer, Marker, Pen, Report, Stamp, Tool, Truck, Twice, Vehicle


# One chain.
def select_join_relationship(session: Session):
    return session.execute(select(Box).join(Box.pens)).all()


def select_join_secondary(session: Session):
    return session.execute(select(Pen).join(Pen.markers)).all()


def select_join_on_relationship(session: Session):
    return session.execute(select(Box).join(Pen, Box.pens)).all()


def select_where_any(session: Session):
    return session.execute(select(Box).where(Box.pens.any())).all()


def select_where_other(session: Session):
    return session.execute(select(Box).where(Box.id == Pen.box_id)).all()


def select_where_alias(session: Session):
    p = aliased(Pen)
    return session.execute(select(Box).where(p.box_id == Box.id)).all()


def select_exists(session: Session):
    return session.execute(select(Box).where(exists().where(Pen.box_id == Box.id))).all()


def select_add_columns(session: Session):
    return session.execute(select(Box.id).add_columns(Pen.id)).all()


def select_joinedload(session: Session):
    return session.execute(select(Box).options(joinedload(Box.pens))).unique().all()


def select_selectinload(session: Session):
    return session.execute(select(Box).options(selectinload(Box.pens))).all()


def select_load_only(session: Session):
    return session.execute(select(Box).options(load_only(Box.id))).all()


def select_relationship(session: Session):
    return session.execute(select(Box.pens)).all()


def select_labels(session: Session):
    return session.execute(select(Pen.id.label("pen"), func.max(Pen.box_id).label("box"))).all()


def select_other_columns(session: Session):
    return session.execute(select(Box).with_only_columns(Pen.id)).all()


def select_joined_columns(session: Session):
    return session.execute(select(Box).join(Pen).with_only_columns(Pen.id)).all()


def select_many_to_one(session: Session):
    return session.execute(select(Pen).where(Pen.box == None)).all()  # noqa: E711


def select_filter_by_owner(session: Session):
    return session.execute(select(Pen).filter_by(box=None)).all()


def select_filter_by_unread(session: Session):
    return session.execute(select(Report).filter_by(total=1)).all()


def select_literal_order(session: Session):
    return session.execute(select(Box).order_by(literal_column("(select max(id) from pen)"))).all()


def select_expression(session: Session):
    return session.execute(select(Report)).all()


def select_expression_id(session: Session):
    return session.execute(select(Report.id)).all()


def select_vehicle_id(session: Session):
    return session.execute(select(Vehicle.id)).all()


def select_hammer(session: Session):
    return session.execute(select(Hammer)).all()


def select_shadowed(session: Session):
    return (lambda Box: session.execute(select(Box)).all())(Pen)


def delete_any(session: Session):
    session.execute(delete(Box).where(Box.pens.any()).execution_options(synchronize_session=False))


def select_flask_runs():
    return lib.first_or_404(select(Shop)), lib.paginate(select(Shop).order_by(Shop.id), page=1, per_page=5)


def update_plain(session: Session):
    session.execute(update(Pen).where(Pen.id == 1).values(label="x"))


def get_report(session: Session):
    return session.get(Report, 1)


# A held statement.
def held_run(session: Session):
    statement = select(Box)
    return session.execute(statement).all()


def held_where(session: Session):
    statement = select(Box).where(Box.id == 1)
    statement = statement.where(Box.label == "x").order_by(Box.id)
    return session.scalars(statement).all()


def held_where_other(session: Session):
    statement = select(Box)
    statement = statement.where(Box.id == Pen.box_id)
    return session.scalars(statement).all()


def held_other_name(session: Session):
    first = select(Box)
    second = first.join(Pen)
    return session.scalars(second).all()


def held_columns(session: Session):
    statement = select(Box)
    return session.execute(statement.with_only_columns(Pen.id)).all()


def held_total(session: Session):
    statement = select(Box).join(Box.pens).where(Pen.label == "x")
    total = statement.with_only_columns(func.count()).order_by(None)
    return session.execute(total).scalar_one(), session.execute(statement.limit(3)).all()


def held_count_only(session: Session):
    statement = select(Box).where(Box.id > 0, Box.label == "x")
    return session.execute(statement.with_only_columns(func.count())).scalar_one()


def select_correlated(session: Session):
    first = select(Pen).correlate(Box).with_only_columns(Pen.id).where(Pen.box_id == Box.id).limit(1).scalar_subquery()
    return session.execute(select(Box.id, first)).all()


def text_tool(session: Session):
    return session.execute(text("SELECT id FROM tool")).all()


def held_update_other(session: Session):
    statement = update(Box).values(label="x")
    statement = statement.where(Box.id == Pen.box_id)
    session.execute(statement.execution_options(synchronize_session=False))


# Legacy queries.
def query_property():
    return Pen.query.filter(Pen.label == "x").all()


def query_stamp():
    return Stamp.query.first()


def query_hammer():
    return Hammer.query.all()


def query_hammer_delete():
    return Hammer.query.delete()


def query_twice():
    return Twice.query.all()


def query_vehicle_count():
    return Vehicle.query.count()


def query_truck():
    return Truck.query.filter(Truck.load == 1).all()


def query_report_count():
    return Report.query.count()


def query_expression(session: Session):
    return session.query(Report.pens).all()


def query_hybrid(session: Session):
    return session.query(Report.total).all()


def query_label(session: Session):
    return session.query(func.count(Pen.id).label("n")).scalar()


def query_owner(session: Session):
    box = session.query(Box).first()
    return session.query(Pen).filter(Pen.box == box).all()


def query_not_owner(session: Session):
    return session.query(Pen).filter(Pen.box != None).all()  # noqa: E711


def query_owner_label(session: Session):
    return session.query(Pen).filter(Pen.box.has(label="x")).all()


def query_from_entities(session: Session):
    return session.query(Box).select_from(Pen).with_entities(Pen.id).all()


def query_column_name(session: Session):
    owner = Pen.box_id
    return session.query(Box).filter(Box.id == owner).all()


def query_filter_by_unread(session: Session):
    return session.query(Report).filter_by(total=1).all()


def query_shadowed():
    return (lambda Box: Box.query.all())(Pen)


def query_held_join(session: Session):
    q = session.query(Box)
    return q.join(Pen).all()


def query_held_options(session: Session):
    q = session.query(Box)
    return q.options(joinedload(Box.pens)).all()


def query_held_entities(session: Session):
    q = session.query(Box)
    return q.with_entities(Pen.id).all()


def query_held_passed(session: Session):
    q = session.query(Box)
    return with_pens(q).all()


def query_held_twice(session: Session):
    q = session.query(Box)
    n = q.count()
    return n, q.filter(Box.id > 0).all()


def query_held_replaced(session: Session):
    q = session.query(Box)
    q = q.with_entities(Pen.id)
    return q.all()


def query_held_looped(session: Session):
    q = session.query(Marker)
    return [m.id for m in q]


def query_no_pens(session: Session):
    return session.query(Box).filter(Box.pens == None).all()  # noqa: E711


def query_from_join_entities(session: Session):
    return session.query(Box).select_from(Pen).join(Marker, Marker.id == Pen.id).with_entities(Pen.id).all()


def query_held_inner(session: Session):
    q = session.query(Box)

    def run(Box=Pen):
        return q.filter(Box.id == 1).all()

    return run()


def query_held_or_other(session: Session, flag):
    q = session.query(Box).filter(Box.id == 7)
    if flag:
        q = pens(session)
    q.delete()


def pens(session: Session):
    return session.query(Pen).filter(Pen.id == 7)


def with_pens(q):
    return q.join(Pen)


def tools(session: Session):
    return session.query(Tool).all()

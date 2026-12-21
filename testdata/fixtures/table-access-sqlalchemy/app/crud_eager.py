from sqlalchemy import select
from sqlalchemy.orm import Session

from app.eager import Author, Book, Note, Poster, Review, Reviewer, Vehicle


def authors(session: Session):
    return session.scalars(select(Author)).unique().all()


def author_ids(session: Session):
    return session.scalars(select(Author.id)).all()


def books(session: Session):
    return session.scalars(select(Book)).all()


def notes(session: Session):
    return session.scalars(select(Note)).all()


def review(session: Session, rid: int):
    return session.get(Review, rid)


def reviewers(session: Session):
    return session.scalars(select(Reviewer)).all()


def vehicles(session: Session):
    return session.scalars(select(Vehicle)).all()


def posters(session: Session):
    return session.scalars(select(Poster)).all()

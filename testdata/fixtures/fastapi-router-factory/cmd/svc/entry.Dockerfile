FROM python:3.14-slim
WORKDIR /srv
COPY . /srv
ENTRYPOINT ["/srv/entrypoint"]
# N13b: with an ENTRYPOINT, CMD only gives its arguments.
CMD ["uvicorn", "--factory", "cmdapp.main:neg_entry"]

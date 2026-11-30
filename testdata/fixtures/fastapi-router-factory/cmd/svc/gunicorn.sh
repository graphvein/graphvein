#!/bin/sh
# K8: gunicorn's call form with uvicorn's worker.
exec gunicorn -k uvicorn.workers.UvicornWorker -w 2 --bind 127.0.0.1:8008 'cmdapp.main:create_gunicorn()'
# N4: a config file can change the app or the worker.
gunicorn -c conf.py -k uvicorn.workers.UvicornWorker 'cmdapp.main:neg_config()'
# N5: another worker class.
gunicorn -k uvicorn_worker.UvicornWorker 'cmdapp.main:neg_worker()'
# N14: --work is an abbreviation argparse would accept.
gunicorn --work 2 -k uvicorn.workers.UvicornWorker 'cmdapp.main:neg_abbrev()'

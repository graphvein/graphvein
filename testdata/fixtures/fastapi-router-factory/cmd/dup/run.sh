#!/bin/sh
# N9b: cmdapp.main resolves here and under the cmd/svc package root.
uvicorn --factory cmdapp.main:neg_ambiguous

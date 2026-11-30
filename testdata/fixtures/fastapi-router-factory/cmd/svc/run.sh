#!/bin/sh
set -e
# K1: a top-level command.
uvicorn --factory cmdapp.main:create_sh --host 0.0.0.0 --port 8001 --reload --no-access-log
# N1: no --factory (uvicorn calls the function anyway: served, conditional).
uvicorn cmdapp.main:neg_nofactory
# N2: fastapi run has no factory form.
fastapi run --entrypoint cmdapp.main:neg_fastapi
# N3: --fac is no uvicorn option (click has no abbreviations).
uvicorn --fac cmdapp.main:neg_option
# N6: a variable in an option.
uvicorn --factory --port "$PORT" cmdapp.main:neg_subst
# N8: an attribute path.
uvicorn --factory cmdapp.main:neg_attr.app
# N9: no such module.
uvicorn --factory missing.main:neg_module
# N10: an async function runs no body when called.
uvicorn --factory cmdapp.main:neg_async
# N11: a factory needing an argument (uvicorn exits).
uvicorn --factory cmdapp.main:neg_needs
# N12: inside an if block.
if [ -n "$SERVE" ]; then
  uvicorn --factory cmdapp.main:neg_position
fi
# N13: after ||.
true || uvicorn --factory cmdapp.main:neg_orpos
# N15 (T108 B8): a cd inside an if block is not followed, so the later
# commands of the script start nothing (uvicorn would run from cmd/).
if [ -d .. ]; then cd ..; fi
uvicorn --factory cmdapp.main:neg_lost

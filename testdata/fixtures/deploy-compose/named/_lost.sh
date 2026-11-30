#!/bin/sh
# T108 B8 (DC-S1): cd commands the reading does not follow. Compose runs
# both commands from named/stack and reads stack/lost.yml; the reading
# claims no file for either (unknown working directory), and never
# named/lost.yml.
(cd stack && docker compose -f lost.yml up -d)
if true; then cd stack; fi
docker compose -f lost.yml ps

#!/bin/sh
# T096 (row DC-S1): compose files named with -f, whatever their names.
docker compose -f stack/dev.docker-compose.yml --profile web -f=stack/extra.yaml up -d
docker-compose --file stack/legacy-stack.yml config
# Not named: -f after the subcommand, an unknown global option, an expansion.
docker compose logs -f stack/not-named.yml
docker compose --bogus -f stack/not-named.yml up
docker compose -f "$STACK" up

serve:
	cd svc && uv run uvicorn --factory cmdapp.main:create_make --port 8004

# K9: names stack-k9.yml as a compose file (row DC-S1, T096).
stack:
	docker compose -f stack-k9.yml up

.PHONY: serve stack

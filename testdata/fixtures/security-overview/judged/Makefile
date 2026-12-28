# Trap: references to variables of the shell, written with two dollar signs.
run:
	cp judged/.env.docker .env
	APP_DSN="pgsql:host=db;dbname=app;password=$$pg_password" ./run
	APP_PASSWORD="$$pg_password" ./run
	API_PASSWORD="planted-make-1" ./run

#!/bin/sh
# The prefix of this start script may be the one in use.
exec java -Dserver.servlet.context-path=/scripted -jar app.jar

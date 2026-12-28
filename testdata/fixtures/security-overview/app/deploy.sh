#!/bin/sh
DB_PASSWORD="planted-shell-1"
export API_TOKEN=$(cat token)
mysql --password=planted-shell-2 --host=db

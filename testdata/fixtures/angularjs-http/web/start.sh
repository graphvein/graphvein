#!/usr/bin/env bash
ROOT=/usr/share/nginx/html

if [ -n "$1" ]
then
    exec "$@"
fi

if [ -n "$STATS_KEY" ]
then
    sed -i "s|STATS_KEY|$STATS_KEY|" $ROOT/stats-on.html
    cp $ROOT/stats-on.html $ROOT/stats.html
else
    cp $ROOT/stats-off.html $ROOT/stats.html
fi
chmod 644 $ROOT/stats.html

envsubst '${ORDERS_HOST} ${USERS_HOST}' < /etc/nginx/conf.d/default.conf.template > /etc/nginx/conf.d/default.conf

if [ -f /tmp/module.so ]
then
    mv /tmp/module.so /usr/lib/nginx/modules
    cat - /etc/nginx/nginx.conf << END > /tmp/nginx.conf
# tracing
load_module modules/module.so;
env SERVICE_NAME;
END
    mv /tmp/nginx.conf /etc/nginx/nginx.conf
else
    sed -i '1,2d' /etc/nginx/conf.d/default.conf
fi

exec nginx -g "daemon off;"

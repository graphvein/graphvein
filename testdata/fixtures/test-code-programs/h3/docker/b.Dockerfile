FROM node:22
WORKDIR /srv
COPY svc/b/ .
CMD node src/testing/start

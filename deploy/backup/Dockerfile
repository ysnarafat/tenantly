ARG POSTGRES_IMAGE=postgres:18-alpine
FROM ${POSTGRES_IMAGE}
USER root
RUN apk add --no-cache age bash aws-cli util-linux tzdata
COPY deploy/backup/backup.sh /usr/local/bin/tenantly-backup
USER postgres
ENTRYPOINT ["bash", "/usr/local/bin/tenantly-backup"]

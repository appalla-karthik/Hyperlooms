ARG KC_DB=postgres
FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2 AS ssh-client
RUN apk add --no-cache openssh-client-default && mkdir /client \
    && cp -L /usr/bin/ssh /usr/lib/libcrypto.so.3 /usr/lib/libz.so.1 /client/ \
    && cp -L /lib/ld-musl-*.so.1 /client/loader

FROM quay.io/keycloak/keycloak:26.8.3@sha256:d4b6ba7b426d96b94d4b47d631d6eaa435c86a4857785491522aec92c51bc222 AS base
ARG KC_DB
ENV KC_DB=${KC_DB} KC_HEALTH_ENABLED=true
RUN /opt/keycloak/bin/kc.sh build
COPY --chown=1000:0 themes/hyperlooms/ /opt/keycloak/themes/hyperlooms/
COPY --chown=1000:0 hosted/hyperlooms-realm.json /opt/keycloak/data/import/hyperlooms-realm.json
RUN sed -i 's|http://localhost:3000/|https://hyperlooms.adrsk.com/|g' /opt/keycloak/themes/hyperlooms/login/messages/messages_en.properties
ENV KC_HTTP_ENABLED=true KC_HTTP_PORT=8080 KC_PROXY_HEADERS=xforwarded \
    KC_CACHE=local KC_DB_POOL_INITIAL_SIZE=1 KC_DB_POOL_MIN_SIZE=1 KC_DB_POOL_MAX_SIZE=5 \
    JAVA_OPTS_KC_HEAP="-Xms48m -Xmx192m -XX:ActiveProcessorCount=2 -XX:TieredStopAtLevel=1"
# Use the platform-provided HTTPS origin. Never derive the issuer from a request.
ENTRYPOINT ["/bin/sh", "-ec", "export KC_HOSTNAME=\"${KC_HOSTNAME:-${RENDER_EXTERNAL_URL:?Set KC_HOSTNAME or RENDER_EXTERNAL_URL}}\"; exec /opt/keycloak/bin/kc.sh start --optimized --import-realm"]

FROM base AS postgres

FROM base AS mariadb
# A reconnected SSH process invalidates every pooled TCP session.
RUN echo 'quarkus.datasource.jdbc.validate-on-borrow=true' >> /opt/keycloak/conf/quarkus.properties
# Keep the musl client and its libraries isolated from Keycloak's JVM.
COPY --from=ssh-client /client/ /opt/ssh/
COPY hosted/start-mariadb.sh /opt/ssh/start.sh
ENTRYPOINT ["/bin/bash", "/opt/ssh/start.sh"]

FROM ${KC_DB} AS runtime

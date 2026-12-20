ARG KC_DB=postgres
FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2 AS ssh-client
RUN apk add --no-cache openssh-client-default && mkdir /client \
    && cp -L /usr/bin/ssh /usr/lib/libcrypto.so.3 /usr/lib/libz.so.1 /client/ \
    && cp -L /lib/ld-musl-*.so.1 /client/loader

FROM quay.io/keycloak/keycloak:26.8.3@sha256:d4b6ba7b426d96b94d4b47d631d6eaa435c86a4857785491522aec92c51bc222 AS keycloak

FROM eclipse-temurin:17-jdk-jammy@sha256:96ac8197b2cbc2bb0f9fbcbf91dbb0015f43b3c76a1cb351892da12e7bb91bed AS mail-build
COPY --from=keycloak /opt/keycloak/lib/lib/main/ /kc/lib/
COPY hosted/mail/HyperloomsEmailFactory.java hosted/mail/MailTest.java /src/
RUN mkdir -p /classes/META-INF/services \
    && javac -proc:none -classpath '/kc/lib/*' -d /classes /src/HyperloomsEmailFactory.java \
    && echo dev.hyperlooms.identity.HyperloomsEmailFactory > /classes/META-INF/services/org.keycloak.email.EmailSenderProviderFactory \
    && jar cf /hyperlooms-mail.jar -C /classes . \
    && javac -proc:none -classpath '/kc/lib/*:/hyperlooms-mail.jar' -d /tests /src/MailTest.java \
    && java -classpath '/kc/lib/*:/hyperlooms-mail.jar:/tests' dev.hyperlooms.identity.MailTest \
    && touch -m --date=@1743465600 /hyperlooms-mail.jar

COPY themes/hyperlooms/email/ /email/
COPY hosted/mail/MailThemeTest.java /src/
RUN java -classpath '/kc/lib/*' /src/MailThemeTest.java /email

FROM keycloak AS base
ARG KC_DB
ENV KC_DB=${KC_DB} KC_HEALTH_ENABLED=true
COPY --from=mail-build --chown=1000:0 /hyperlooms-mail.jar /opt/keycloak/providers/
RUN /opt/keycloak/bin/kc.sh build --spi-email-sender--provider=hyperlooms
COPY --chown=1000:0 themes/hyperlooms/login/ /opt/keycloak/themes/hyperlooms/login/
COPY --from=mail-build --chown=1000:0 /email/ /opt/keycloak/themes/hyperlooms/email/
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

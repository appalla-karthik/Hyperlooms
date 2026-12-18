FROM quay.io/keycloak/keycloak:26.8.3@sha256:d4b6ba7b426d96b94d4b47d631d6eaa435c86a4857785491522aec92c51bc222
ENV KC_DB=postgres KC_HEALTH_ENABLED=true
RUN /opt/keycloak/bin/kc.sh build
COPY --chown=1000:0 themes/hyperlooms/ /opt/keycloak/themes/hyperlooms/
COPY --chown=1000:0 hosted/hyperlooms-realm.json /opt/keycloak/data/import/hyperlooms-realm.json
RUN sed -i 's|http://localhost:3000/|https://hyperlooms.adrsk.com/|g' /opt/keycloak/themes/hyperlooms/login/messages/messages_en.properties
ENV KC_HOSTNAME=https://auth.hyperlooms.adrsk.com \
    KC_HTTP_ENABLED=true KC_HTTP_PORT=8080 KC_PROXY_HEADERS=xforwarded \
    KC_CACHE=local KC_DB_POOL_INITIAL_SIZE=1 KC_DB_POOL_MIN_SIZE=1 KC_DB_POOL_MAX_SIZE=5 \
    JAVA_OPTS_KC_HEAP="-Xms48m -Xmx192m -XX:ActiveProcessorCount=2 -XX:TieredStopAtLevel=1"
ENTRYPOINT ["/opt/keycloak/bin/kc.sh"]
CMD ["start","--optimized","--import-realm"]

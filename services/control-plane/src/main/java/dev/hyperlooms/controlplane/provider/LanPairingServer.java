package dev.hyperlooms.controlplane.provider;

import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.KeyFactory;
import java.security.KeyStore;
import java.security.MessageDigest;
import java.security.cert.Certificate;
import java.security.cert.CertificateFactory;
import java.security.cert.X509Certificate;
import java.security.spec.PKCS8EncodedKeySpec;
import java.util.Base64;
import java.util.Map;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;

import javax.net.ssl.KeyManagerFactory;
import javax.net.ssl.SSLContext;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.sun.net.httpserver.HttpsConfigurator;
import com.sun.net.httpserver.HttpsExchange;
import com.sun.net.httpserver.HttpsServer;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.support.TransactionTemplate;

/** Dedicated private TLS listener. No REST, issuer keys or job operations are served here. */
final class LanPairingServer implements AutoCloseable {
    private final ObjectMapper json = new ObjectMapper();
    private final ThreadPoolExecutor workers = new ThreadPoolExecutor(4, 4, 0, TimeUnit.SECONDS,
            new ArrayBlockingQueue<>(16));
    private final HttpsServer server;
    private final LanPairingService service;
    private final byte[] pin;
    private final String ca;
    private final String grpcAddress;
    private final X509Certificate leaf;

    LanPairingServer(JdbcTemplate jdbc, TransactionTemplate transactions,
            ProviderEnrollmentService enrollment, ProviderIdentityService identities,
            Path helper, Path directory, InetAddress address, int grpcPort) throws Exception {
        if (address.getAddress().length != 4 || !(address.isSiteLocalAddress() || address.isLoopbackAddress())
                || !helper.isAbsolute() || !Files.isExecutable(helper) || !directory.isAbsolute()) {
            throw new IllegalArgumentException("Invalid private LAN pairing configuration");
        }
        grpcAddress = address.getHostAddress() + ":" + grpcPort;
        ca = Files.readString(directory.resolve("ca.pem"));
        try (var input = Files.newInputStream(directory.resolve("server.pem"))) {
            leaf = (X509Certificate) CertificateFactory.getInstance("X.509").generateCertificate(input);
        }
        leaf.checkValidity();
        pin = MessageDigest.getInstance("SHA-256").digest(leaf.getEncoded());
        service = new LanPairingService(jdbc, transactions, enrollment, identities, helper, directory, pin);
        String key = Files.readString(directory.resolve("server.key"))
                .replace("-----BEGIN PRIVATE KEY-----", "").replace("-----END PRIVATE KEY-----", "");
        var privateKey = KeyFactory.getInstance("EC").generatePrivate(
                new PKCS8EncodedKeySpec(Base64.getMimeDecoder().decode(key)));
        var keys = KeyStore.getInstance("PKCS12");
        keys.load(null, null);
        keys.setKeyEntry("server", privateKey, new char[0], new Certificate[] {leaf});
        var managers = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm());
        managers.init(keys, new char[0]);
        var tls = SSLContext.getInstance("TLS");
        tls.init(managers.getKeyManagers(), null, null);
        server = HttpsServer.create(new InetSocketAddress(address, 9092), 16);
        server.setHttpsConfigurator(new HttpsConfigurator(tls));
        server.setExecutor(workers);
        server.createContext("/pair", exchange -> handle((HttpsExchange) exchange));
        server.start();
    }

    ProviderEnrollmentInvite issue(String owner) {
        if (leaf.getNotAfter().getTime() <= System.currentTimeMillis() + 900_000L) {
            throw new IllegalStateException("Renew the LAN test issuer before pairing");
        }
        var invite = service.issue(owner);
        // The local agent checks the TLS leaf pin before sending any bearer material.
        byte[] code = ByteBuffer.allocate(52).put(server.getAddress().getAddress().getAddress())
                .put(pin, 0, 16).put(Base64.getUrlDecoder().decode(invite.token())).array();
        return new ProviderEnrollmentInvite(invite.inviteId(),
                "HL1-" + Base64.getUrlEncoder().withoutPadding().encodeToString(code), invite.expiresAt());
    }

    private void handle(HttpsExchange exchange) throws IOException {
        try (exchange) {
            exchange.getResponseHeaders().set("Cache-Control", "no-store");
            exchange.getResponseHeaders().set("Connection", "close");
            InetAddress remote = exchange.getRemoteAddress().getAddress();
            String auth = exchange.getRequestHeaders().getFirst("Authorization");
            String path = exchange.getRequestURI().toString();
            if (!(remote.isSiteLocalAddress() || remote.isLoopbackAddress())
                    || !"POST".equals(exchange.getRequestMethod()) || auth == null || !auth.startsWith("Bearer ")
                    || !("/pair/node".equals(path) || "/pair/activate".equals(path))) {
                exchange.sendResponseHeaders(403, -1);
                return;
            }
            byte[] body = exchange.getRequestBody().readNBytes(4097);
            if (body.length > 4096) {
                exchange.sendResponseHeaders(413, -1);
                return;
            }
            String token = auth.substring(7);
            byte[] response;
            try {
                var node = service.lookup(token);
                if (path.equals("/pair/node")) {
                    response = json.writeValueAsBytes(Map.of("nodeId", node));
                } else {
                    String certificate = service.activate(token, new String(body, StandardCharsets.US_ASCII));
                    response = json.writeValueAsBytes(Map.of("nodeId", node, "grpcAddress", grpcAddress,
                            "clientCertPem", certificate, "serverCaPem", ca));
                }
            } catch (EnrollmentDeniedException ex) {
                exchange.sendResponseHeaders(403, -1);
                return;
            } catch (RuntimeException ex) {
                exchange.sendResponseHeaders(503, -1);
                return;
            }
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, response.length);
            exchange.getResponseBody().write(response);
        }
    }

    @Override
    public void close() {
        server.stop(1);
        workers.shutdownNow();
    }
}

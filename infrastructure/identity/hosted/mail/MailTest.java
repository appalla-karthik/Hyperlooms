package dev.hyperlooms.identity;

import com.sun.net.httpserver.HttpServer;
import java.net.InetSocketAddress;
import java.net.URI;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicInteger;
import org.keycloak.email.EmailException;
import org.keycloak.util.JsonSerialization;

/** Exercises the transport without a real credential, recipient or network beyond loopback. */
public final class MailTest {
    public static void main(String[] args) throws Exception {
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        var status = new AtomicInteger(200);
        var count = new AtomicInteger();
        var endpoint = URI.create("http://127.0.0.1:" + server.getAddress().getPort() + "/emails");
        server.createContext("/emails", request -> {
            try (request) {
                var payload = JsonSerialization.readValue(request.getRequestBody(), Map.class);
                if (!request.getRequestMethod().equals("POST")
                        || !"Bearer local-test".equals(request.getRequestHeaders().getFirst("Authorization"))
                        || !payload.equals(Map.of(
                                "from", "Hyperlooms <sender@example.invalid>",
                                "to", List.of("test@example.invalid"),
                                "subject", "Verify email",
                                "text", "Test link",
                                "html", "<p>Test link</p>"))) {
                    request.sendResponseHeaders(400, -1);
                    return;
                }
                count.incrementAndGet();
                request.getResponseHeaders().add("Location", endpoint.toString());
                request.sendResponseHeaders(status.get(), -1);
            }
        });
        server.start();
        try {
            var sender = new HyperloomsEmailFactory.Sender(endpoint, "local-test", "sender@example.invalid");
            send(sender, "test@example.invalid");
            for (int code : new int[] {307, 401, 429, 500}) {
                status.set(code);
                expectFailure(sender, "test@example.invalid");
            }
            status.set(200);
            expectFailure(sender, "test@example.invalid,other@example.invalid");
            expectFailure(new HyperloomsEmailFactory.Sender(endpoint, null, "sender@example.invalid"),
                    "test@example.invalid");
            if (count.get() != 5) throw new AssertionError("Unexpected retry or redirect");
            System.out.println("PASS: delivery, redirect refusal, errors, single recipient and missing key");
        } finally {
            server.stop(0);
        }
    }

    private static void send(HyperloomsEmailFactory.Sender sender, String address) throws EmailException {
        sender.send(Map.of(), address, "Verify email", "Test link", "<p>Test link</p>");
    }

    private static void expectFailure(HyperloomsEmailFactory.Sender sender, String address) {
        try {
            send(sender, address);
            throw new AssertionError("Expected delivery failure");
        } catch (EmailException expected) {
            if (expected.getMessage().contains("local-test")) throw new AssertionError("Leaked key");
        }
    }
}

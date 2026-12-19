package dev.hyperlooms.identity;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;
import org.keycloak.email.DefaultEmailSenderProviderFactory;
import org.keycloak.email.EmailException;
import org.keycloak.email.EmailSenderProvider;
import org.keycloak.models.KeycloakSession;
import org.keycloak.util.JsonSerialization;

/** Keep Keycloak's action tokens and templates. Only replace delivery for the hosted app realm. */
public final class HyperloomsEmailFactory extends DefaultEmailSenderProviderFactory {
    private static final URI ENDPOINT = URI.create("https://api.resend.com/emails");
    private static final Pattern MAILBOX = Pattern.compile("[^\\s,;<>@\\p{Cntrl}]+@[^\\s,;<>@\\p{Cntrl}]+");
    private static final HttpClient HTTP = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(5))
            .followRedirects(HttpClient.Redirect.NEVER)
            .build();

    @Override
    public String getId() {
        return "hyperlooms";
    }

    @Override
    public EmailSenderProvider create(KeycloakSession session) {
        var realm = session.getContext().getRealm();
        String key = System.getenv("HL_RESEND_API_KEY");
        String sender = System.getenv("HL_EMAIL_FROM");
        if (realm == null || !"hyperlooms".equals(realm.getName()) || (key == null && sender == null)) {
            return super.create(session);
        }
        return new Sender(ENDPOINT, key, sender);
    }

    static final class Sender implements EmailSenderProvider {
        private final URI endpoint;
        private final String key;
        private final String sender;

        Sender(URI endpoint, String key, String sender) {
            this.endpoint = endpoint;
            this.key = key;
            this.sender = sender;
        }

        @Override
        public void validate(Map<String, String> ignored) throws EmailException {
            if (key == null || key.isBlank() || sender == null || !MAILBOX.matcher(sender).matches()) {
                throw new EmailException("Check HL_RESEND_API_KEY and HL_EMAIL_FROM");
            }
        }

        @Override
        public void send(Map<String, String> config, String address, String subject, String text, String html)
                throws EmailException {
            validate(config);
            if (address == null || !MAILBOX.matcher(address).matches()) {
                throw new EmailException("Expected one recipient");
            }
            Map<String, Object> message = new LinkedHashMap<>();
            message.put("from", "Hyperlooms <" + sender + ">");
            message.put("to", List.of(address));
            message.put("subject", subject);
            if (text != null) message.put("text", text);
            if (html != null) message.put("html", html);
            try {
                HttpRequest request = HttpRequest.newBuilder(endpoint)
                        .timeout(Duration.ofSeconds(10))
                        .header("Authorization", "Bearer " + key)
                        .header("User-Agent", "Hyperlooms-Keycloak/1.0")
                        .header("Content-Type", "application/json")
                        .POST(HttpRequest.BodyPublishers.ofByteArray(JsonSerialization.writeValueAsBytes(message)))
                        .build();
                int status = HTTP.send(request, HttpResponse.BodyHandlers.discarding()).statusCode();
                if (status != 200) {
                    throw new EmailException("Mail provider returned HTTP " + status);
                }
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                throw new EmailException("Mail delivery interrupted");
            } catch (IOException | IllegalArgumentException e) {
                // HTTP exceptions may contain header values or other sensitive request data.
                throw new EmailException("Mail delivery failed");
            }
        }

        @Override
        public void close() {}
    }
}

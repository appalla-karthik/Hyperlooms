import freemarker.template.Configuration;
import freemarker.template.TemplateMethodModelEx;
import java.io.File;
import java.io.StringWriter;
import java.util.List;
import java.util.Map;

/** Render the exact theme shipped in the image with Keycloak's version of FreeMarker. */
public final class MailThemeTest {
    public static void main(String[] args) throws Exception {
        String url = "https://example.invalid/action?key=test&client_id=web";
        for (String format : List.of("html", "text")) {
            boolean html = format.equals("html");
            var config = new Configuration(Configuration.VERSION_2_3_35);
            config.setDefaultEncoding("UTF-8");
            config.setDirectoryForTemplateLoading(new File(args[0], format));
            for (String scenario : List.of("email-verification", "password-reset", "google", "github")) {
                boolean linking = scenario.equals("google") || scenario.equals("github");
                String template = linking ? "identity-provider-link" : scenario;
                var output = new StringWriter();
                config.getTemplate(template + ".ftl").process(Map.of(
                        "link", url, "linkExpiration", 17,
                        "linkExpirationFormatter", (TemplateMethodModelEx) values -> values.get(0) + " minutes",
                        "identityProviderAlias", scenario,
                        "identityProviderDisplayName", scenario.equals("google") ? "Google" : "GitHub",
                        "identityProviderContext", Map.of("username", "test<user>")), output);
                String body = output.toString();
                String target = html ? "href=\"" + url.replace("&", "&amp;") + "\"" : url;
                if (!body.contains(target) || !body.contains("17 minutes")
                        || !body.contains("Big ideas. Shared power.")
                        || (linking && !body.contains(html ? "test&lt;user&gt;" : "test<user>"))) {
                    throw new AssertionError("Invalid " + format + " email for " + scenario);
                }
            }
        }
        System.out.println("PASS: branded verification, reset and account linking emails (HTML and text)");
    }
}

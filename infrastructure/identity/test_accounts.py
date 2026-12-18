import unittest
from unittest.mock import patch

from accounts import main, provider, smtp_config


class AccountSettingsTest(unittest.TestCase):
    def test_combined_interactive_setup(self):
        with (patch("sys.argv", ["accounts.py", "gmail", "google", "github"]),
              patch("sys.stdin.isatty", return_value=True),
              patch("builtins.input", side_effect=["me@example.org", "a", "b"]),
              patch("accounts.getpass", side_effect=["test app", "google-test", "github-test"]),
              patch("accounts.auth", return_value="local"),
              patch("accounts.call") as update,
              patch("accounts.upsert") as save,
              patch("accounts.status"), patch("builtins.print") as output):
            main()
            payload = update.call_args.kwargs["payload"]
            self.assertTrue(payload["verifyEmail"])
            self.assertEqual("smtp.gmail.com", payload["smtpServer"]["host"])
            self.assertEqual("testapp", payload["smtpServer"]["password"])
            self.assertEqual(["google", "github"], [c.args[2]["alias"] for c in save.call_args_list])
            for credential in ("testapp", "google-test", "github-test"):
                self.assertNotIn(credential, str(output.call_args_list))

    def test_authenticated_mail_uses_one_tls_mode(self):
        for port, ssl, starttls in (("465", "true", "false"), ("587", "false", "true")):
            config = smtp_config("smtp.example.org", port, "account@example.org", "account", "test")
            self.assertEqual(("true", ssl, starttls),
                             (config["auth"], config["ssl"], config["starttls"]))

    def test_rejects_incomplete_mail_and_plaintext(self):
        for port, sender, password in (("25", "me@example.org", "test"),
                                       ("465", "invalid", "test"), ("587", "me@example.org", "")):
            with self.assertRaises(ValueError):
                smtp_config("smtp.example.org", port, sender, "user", password)

    def test_social_provider_never_silently_links_or_keeps_access_tokens(self):
        for name, scope in (("google", "openid email profile"), ("github", "user:email")):
            config = provider(name, "client", "test")
            self.assertFalse(config["trustEmail"])
            self.assertFalse(config["storeToken"])
            self.assertEqual("first broker login", config["firstBrokerLoginFlowAlias"])
            self.assertEqual(scope, config["config"]["defaultScope"])
            with self.assertRaises(ValueError):
                provider(name, "client", " ")

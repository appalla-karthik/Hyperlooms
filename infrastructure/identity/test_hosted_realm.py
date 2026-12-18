import json
import unittest
from pathlib import Path


class HostedRealmTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        path = Path(__file__).parent / "hosted" / "hyperlooms-realm.json"
        cls.realm = json.loads(path.read_text(encoding="utf-8"))

    def test_first_import_has_no_local_accounts_or_mail_settings(self):
        self.assertEqual("hyperlooms", self.realm["realm"])
        self.assertEqual("all", self.realm["sslRequired"])
        self.assertTrue(self.realm["verifyEmail"])
        self.assertTrue(self.realm["bruteForceProtected"])
        self.assertFalse(self.realm["registrationAllowed"])
        self.assertFalse(self.realm["resetPasswordAllowed"])
        for key in ("users", "smtpServer", "identityProviders"):
            self.assertNotIn(key, self.realm)

    def test_web_client_is_bound_to_the_published_origin(self):
        origin = "https://hyperlooms.adrsk.com"
        client, = self.realm["clients"]
        self.assertEqual("hyperlooms-web", client["clientId"])
        self.assertTrue(client["publicClient"])
        self.assertTrue(client["standardFlowEnabled"])
        self.assertFalse(client["directAccessGrantsEnabled"])
        self.assertFalse(client["serviceAccountsEnabled"])
        self.assertEqual([origin], client["webOrigins"])
        self.assertEqual([origin + "/auth/callback"], client["redirectUris"])
        attrs = client["attributes"]
        self.assertEqual("S256", attrs["pkce.code.challenge.method"])
        self.assertEqual(origin + "/console", attrs["post.logout.redirect.uris"])
        self.assertCountEqual(["jobs:read", "jobs:write"], client["defaultClientScopes"])
        audience, = [m["config"] for m in client["protocolMappers"]
                     if m["protocolMapper"] == "oidc-audience-mapper"]
        self.assertEqual("hyperlooms-api", audience["included.custom.audience"])
        self.assertEqual("true", audience["access.token.claim"])

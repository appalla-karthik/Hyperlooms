"""Exercise real Keycloak broker redirects without sending credentials to providers."""
import os
from pathlib import Path
import subprocess
from uuid import uuid4

from accounts import auth, BASE, NAMES, provider, upsert
from smoke import call


def main():
    name = "hl-broker-smoke-" + uuid4().hex
    path = "/admin/realms/" + name
    token = auth()
    call("POST", BASE + "/admin/realms", token=token, payload={
        "realm": name, "enabled": True, "registrationAllowed": True, "verifyEmail": True,
        "loginTheme": "hyperlooms", "clients": [{
            "clientId": "smoke", "publicClient": True,
            "redirectUris": ["http://localhost:3000/auth/callback"],
            "attributes": {"pkce.code.challenge.method": "S256"}}]})
    try:
        for alias in NAMES:
            for _ in range(2):  # creation and credential rotation
                upsert(token, path, provider(alias, "smoke-" + alias, uuid4().hex))
        env = os.environ.copy()
        env.pop("HYPERLOOMS_IDENTITY_ADMIN_PASSWORD", None)
        subprocess.run(["node", "scripts/broker-browser-smoke.mjs", name],
                       cwd=Path(__file__).resolve().parents[2] / "apps/web",
                       env=env, check=True, timeout=120)
    finally:
        call("DELETE", BASE + path, token=auth())


if __name__ == "__main__":
    main()

"""Interactive provisioning for the local Hyperlooms realm. No secrets in argv or files."""
from __future__ import annotations

import argparse
from getpass import getpass
import os
import re
import subprocess
import sys
from urllib.error import HTTPError, URLError

from smoke import admin_token, call

BASE = "http://127.0.0.1:8180"
REALM = "/admin/realms/hyperlooms-dev"
PROVIDERS = "/identity-provider/instances"
MAILPIT = {"host": "mailpit", "port": "1025", "from": "accounts@hyperlooms.test",
           "fromDisplayName": "Hyperlooms"}
NAMES = {"google": "Google", "github": "GitHub"}


def auth():
    password = os.getenv("HYPERLOOMS_IDENTITY_ADMIN_PASSWORD")
    if not password:
        # Resolve the bootstrap credentials from this project's local container only.
        for key in ("USERNAME", "PASSWORD"):
            value = subprocess.check_output(
                ["docker", "exec", "hyperlooms-foundation-identity-provider-1",
                 "printenv", "KC_BOOTSTRAP_ADMIN_" + key], text=True, timeout=20,
                stderr=subprocess.DEVNULL).rstrip("\r\n")
            if key == "USERNAME":
                os.environ.setdefault("HYPERLOOMS_IDENTITY_ADMIN_USER", value)
            else:
                password = value
    return admin_token(BASE, password)


def smtp_config(host, port, sender, username, password):
    host = host.lower().strip()
    if (not re.fullmatch(r"[a-z0-9-]+(?:\.[a-z0-9-]+)+", host)
            or port not in ("465", "587")
            or not re.fullmatch(r"[^\s<>@]+@[^\s<>@]+\.[^\s<>@]+", sender)
            or not username.strip() or not password.strip()):
        raise ValueError("Enter an SMTP hostname, port 465 or 587, sender, user and secret.")
    return {"host": host, "port": port, "from": sender, "fromDisplayName": "Hyperlooms",
            "user": username, "password": password, "auth": "true",
            "ssl": "true" if port == "465" else "false",
            "starttls": "true" if port == "587" else "false"}


def provider(alias, client, secret):
    if alias not in NAMES or not client.strip() or not secret.strip():
        raise ValueError("Both OAuth client ID and client secret are required.")
    return {"alias": alias, "displayName": NAMES[alias], "providerId": alias,
            "enabled": True, "trustEmail": False, "storeToken": False,
            "firstBrokerLoginFlowAlias": "first broker login",
            "config": {"clientId": client.strip(), "clientSecret": secret.strip(),
                       "syncMode": "IMPORT", "guiOrder": "1" if alias == "google" else "2",
                       "defaultScope": "openid email profile" if alias == "google" else "user:email"}}


def upsert(token, realm, spec):
    endpoint = BASE + realm + PROVIDERS
    target = endpoint + "/" + spec["alias"]
    try:
        previous = call("GET", target, token=token)
    except HTTPError as exc:
        if exc.code != 404:
            raise
        call("POST", endpoint, token=token, payload=spec)
    else:
        if previous["providerId"] != spec["providerId"]:
            raise ValueError("Alias is already in use by a different provider.")
        call("PUT", target, token=token, payload={**previous, **spec})


def status():
    token = auth()
    realm = call("GET", BASE + REALM, token=token)
    print("Email verification:", "required" if realm.get("verifyEmail") else "off")
    host = realm.get("smtpServer", {}).get("host")
    print("Delivery:", "local Mailpit only" if host == "mailpit" else host or "unset")
    providers = call("GET", BASE + REALM + PROVIDERS, token=token)
    for name, title in NAMES.items():
        enabled = any(p["alias"] == name and p.get("enabled") for p in providers)
        print(title, "configured" if enabled else "off")
    print("These are configuration checks. Test delivery and account consent in your browser.")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("features", nargs="*", metavar="FEATURE",
                   help="gmail, smtp, google, github or mailpit. No arguments shows status.")
    features = p.parse_args().features
    delivery = set(features) & {"gmail", "smtp", "mailpit"}
    if len(delivery) > 1 or set(features) - delivery - NAMES.keys():
        p.error("Select one delivery service and/or google and github.")
    if features:
        if not sys.stdin.isatty():
            p.error("Run setup in an interactive terminal.")
        auth()
        mail = None
        if delivery == {"mailpit"}:
            mail = MAILPIT
        elif delivery:
            gmail = "gmail" in delivery
            sender = input("Sender email: ").strip()
            host = "smtp.gmail.com" if gmail else input("SMTP host: ").strip()
            port = "465" if gmail else input("Port (465 SSL or 587 STARTTLS): ").strip()
            username = sender if gmail else input("SMTP username: ").strip()
            password = getpass("Gmail App Password: " if gmail else "SMTP password: ")
            mail = smtp_config(host, port, sender, username,
                               password.replace(" ", "") if gmail else password)
        brokers = []
        for alias in NAMES:
            if alias in features:
                print(NAMES[alias], "callback:",
                      f"http://localhost:8180/realms/hyperlooms-dev/broker/{alias}/endpoint")
                brokers.append(provider(alias, input("Client ID: "), getpass("Client secret: ")))
        if mail:
            call("PUT", BASE + REALM, token=auth(),
                 payload={"smtpServer": mail, "emailTheme": "hyperlooms", "verifyEmail": True})
            print("Updated email settings.")
        for spec in brokers:
            upsert(auth(), REALM, spec)
            print("Updated", spec["displayName"])
    status()


if __name__ == "__main__":
    try:
        main()
    except HTTPError as exc:
        sys.exit(f"Keycloak HTTP {exc.code}. Check admin access and the local realm, then check status.")
    except (URLError, subprocess.SubprocessError, OSError):
        sys.exit("Cannot access local Docker or Keycloak. Start the workspace and retry.")
    except ValueError as exc:
        sys.exit(str(exc))
    except (KeyboardInterrupt, EOFError):
        sys.exit("Setup cancelled.")

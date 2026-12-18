"""Isolated Keycloak login and SSH recovery test. Run from the repo root."""

import base64
import hashlib
import html
import json
import os
import re
import secrets
import subprocess
import time
from contextlib import ExitStack
from urllib.parse import parse_qs, urlsplit

import requests

if not __debug__:
    raise RuntimeError("Run without -O to enable assertions")
net = "hl-check-" + secrets.token_hex(5)
db = net + "-db"
auth = net + "-auth"
pw = secrets.token_urlsafe(30)
env = dict(os.environ, KC_DB_PASSWORD=pw, KC_BOOTSTRAP_ADMIN_PASSWORD=secrets.token_urlsafe(30))


def docker(*args):
    # Docker preserves the supervisor's stderr stream when retrieving logs.
    return subprocess.check_output(
        ["docker", *args],
        env=env,
        text=True,
        stderr=subprocess.STDOUT if args[0] == "logs" else None,
    ).strip()


with ExitStack() as stack:
    docker("network", "create", net)
    stack.callback(docker, "network", "rm", net)

    def start(name, *args):
        docker(
            "run",
            "-d",
            "--name",
            name,
            "--network",
            ("container:" + db if name == net + "-ssh" else net),
            *args,
        )
        stack.callback(docker, "rm", "-fv", name)

    sshd = net + "-ssh"
    env["MARIADB_PASSWORD"] = pw
    start(
        db,
        "--tmpfs",
        "/var/lib/mysql:rw,size=512m",
        "-e",
        "MARIADB_DATABASE=identity",
        "-e",
        "MARIADB_USER=identity",
        "-e",
        "MARIADB_PASSWORD",
        "-e",
        "MARIADB_RANDOM_ROOT_PASSWORD=1",
        "mariadb:10.11",
        "--bind-address=127.0.0.1",
        "--skip-ssl",
        "--wait-timeout=60",
        "--character-set-server=utf8mb4",
        "--collation-server=utf8mb4_unicode_ci",
    )
    for _ in range(90):
        if docker(
            "exec",
            db,
            "sh",
            "-c",
            "healthcheck.sh --connect --innodb_initialized >/dev/null 2>&1 && echo ok || true",
        ):
            break
        time.sleep(1)
    else:
        raise RuntimeError("MariaDB startup failed")
    start(sshd, "hl-sshd:test")
    for _ in range(40):
        if docker(
            "exec", sshd, "sh", "-c", "test -s /etc/ssh/ssh_host_ed25519_key.pub && echo ok || true"
        ):
            break
        time.sleep(1)
    docker(
        "exec",
        sshd,
        "sh",
        "-ec",
        """ssh-keygen -q -t ed25519 -N '' -f /tmp/demo
mkdir -p /home/tunnel/.ssh
echo 'restrict,port-forwarding,permitopen="127.0.0.1:3306",command="/bin/false"' "$(cat /tmp/demo.pub)" > /home/tunnel/.ssh/authorized_keys
chown -R tunnel:tunnel /home/tunnel/.ssh
chmod 700 /home/tunnel/.ssh
chmod 600 /home/tunnel/.ssh/authorized_keys""",
    )
    env["HL_SSH_KEY_B64"] = base64.b64encode(
        (docker("exec", sshd, "cat", "/tmp/demo") + "\n").encode()
    ).decode()
    env["HL_SSH_HOST_KEY"] = " ".join(
        docker("exec", sshd, "cat", "/etc/ssh/ssh_host_ed25519_key.pub").split()[:2]
    )
    start(
        auth,
        "-p",
        "127.0.0.1::8080",
        "--memory=512m",
        "--memory-swap=512m",
        "-e",
        "RENDER_EXTERNAL_URL=https://hl-auth-check.onrender.com",
        "-e",
        "HL_SSH_USER=tunnel",
        "-e",
        "HL_SSH_HOST=" + db,
        "-e",
        "HL_SSH_KEY_B64",
        "-e",
        "HL_SSH_HOST_KEY",
        "-e",
        "KC_DB_URL_DATABASE=identity",
        "-e",
        "KC_DB_USERNAME=identity",
        "-e",
        "KC_DB_PASSWORD",
        "-e",
        "KC_BOOTSTRAP_ADMIN_USERNAME=temporary",
        "-e",
        "KC_BOOTSTRAP_ADMIN_PASSWORD",
        "hl-auth-maria:test",
    )

    base = "http://" + docker("port", auth, "8080/tcp")
    domain = "hl-auth-check.onrender.com"
    headers = {
        "Host": domain,
        "X-Forwarded-Host": domain,
        "X-Forwarded-Port": "443",
        "X-Forwarded-Proto": "https",
        "X-Forwarded-For": "192.0.2.1",
    }
    issuer = "https://" + domain + "/realms/hyperlooms"
    path = "/realms/hyperlooms/.well-known/openid-configuration"
    for i in range(180):
        try:
            resp = requests.get(base + path, headers=headers, timeout=4)
            if resp.ok:
                break
        except requests.RequestException:
            pass
        if docker("inspect", "--format={{.State.Running}}", auth) != "true":
            raise RuntimeError(docker("logs", "--tail", "10", auth))
        time.sleep(2)
    else:
        raise RuntimeError("Keycloak startup timed out")

    assert resp.json()["issuer"] == issuer
    logs = docker("logs", auth)
    assert "wait_timeout=60" not in logs and "Database error during release lock" not in logs
    completed = logs.count("Bootstrap completed")
    # Simulate a failed JVM with a still-running tunnel, as seen after a
    # disconnect during first deployment. Never interrupt a schema migration.
    docker(
        "exec",
        auth,
        "bash",
        "-ec",
        """for p in /proc/[0-9]*/comm; do
            if [[ $(cat "$p") == java ]]; then
                pid=${p%/comm}
                kill -TERM "${pid##*/}"
                exit 0
            fi
        done
        exit 1""",
    )
    for _ in range(120):
        if docker("logs", auth).count("Bootstrap completed") > completed:
            try:
                if requests.get(base + path, headers=headers, timeout=4).ok:
                    break
            except requests.RequestException:
                pass
        time.sleep(2)
    else:
        raise RuntimeError("Keycloak did not recover on the existing tunnel")
    print("Keycloak restarted with persisted realm")

    verifier = secrets.token_urlsafe(40)
    challenge = (
        base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).decode().rstrip("=")
    )
    query = {
        "client_id": "hyperlooms-web",
        "redirect_uri": "https://hyperlooms.adrsk.com/auth/callback",
        "response_type": "code",
        "scope": "openid jobs:read jobs:write",
        "prompt": "login",
        "state": secrets.token_urlsafe(32),
        "nonce": secrets.token_urlsafe(32),
        "code_challenge_method": "S256",
        "code_challenge": challenge,
    }

    def login(**overrides):
        return requests.get(
            base + "/realms/hyperlooms/protocol/openid-connect/auth",
            params={**query, **overrides},
            headers=headers,
            allow_redirects=False,
            timeout=10,
        )

    previous = docker("logs", auth).count("MariaDB greeting received")
    print("Simulating SSH loss")
    docker("restart", "-t", "0", sshd)
    for _ in range(40):
        if docker("logs", auth).count("MariaDB greeting received") > previous:
            break
        time.sleep(1)
    else:
        raise RuntimeError("no recovery")
    # SSH can accept sockets while the pool is replacing dead connections.
    # Retry only the idempotent page fetch, never a credential or token POST.
    print("SSH restored, checking login readiness")
    deadline = time.monotonic() + 60
    while True:
        try:
            form = login()
            if form.status_code < 500:
                break
        except (requests.ConnectionError, requests.Timeout):
            if time.monotonic() >= deadline:
                raise
        if time.monotonic() >= deadline:
            raise RuntimeError("Login unavailable after SSH recovery")
        time.sleep(2)

    assert (
        form.status_code == 200
        and "localhost" not in form.text
        and "landscape.js" in form.text
        and "https://hyperlooms.adrsk.com/" in form.text
    )
    assert login(redirect_uri="https://example.org/auth/callback").status_code == 400
    assert login(code_challenge=None, code_challenge_method=None).status_code in (302, 400)
    print("Callback restrictions OK")
    denied = requests.post(
        base + "/realms/hyperlooms/protocol/openid-connect/token",
        headers=headers,
        data={
            "client_id": "hyperlooms-web",
            "grant_type": "password",
            "username": "demo",
            "password": "demo",
        },
        timeout=10,
    )
    assert denied.json()["error"] == "unauthorized_client", denied.status_code
    print("Password grant denied")

    admin = requests.post(
        base + "/realms/master/protocol/openid-connect/token",
        headers=headers,
        data={
            "client_id": "admin-cli",
            "grant_type": "password",
            "username": "temporary",
            "password": env["KC_BOOTSTRAP_ADMIN_PASSWORD"],
        },
        timeout=12,
    )
    assert admin.status_code == 200, admin.status_code
    password = secrets.token_urlsafe(28)
    user = requests.post(
        base + "/admin/realms/hyperlooms/users",
        headers={**headers, "Authorization": "Bearer " + admin.json()["access_token"]},
        json={
            "username": "privatecheck",
            "enabled": True,
            "firstName": "Test",
            "lastName": "User",
            "email": "test@example.invalid",
            "emailVerified": True,
            "credentials": [{"type": "password", "value": password, "temporary": False}],
        },
        timeout=10,
    )
    assert user.status_code == 201, user.status_code
    form = login()
    action = html.unescape(re.search(r'id="kc-form-login"[^>]*action="([^"]+)"', form.text)[1])
    assert action.startswith(issuer + "/login-actions/")
    cookie = "; ".join(c.name + "=" + c.value for c in form.cookies)
    logged = requests.post(
        base + action[len("https://" + domain) :],
        data={"username": "privatecheck", "password": password},
        headers={**headers, "Cookie": cookie, "Origin": "https://" + domain},
        allow_redirects=False,
        timeout=10,
    )
    assert logged.status_code == 302, logged.status_code
    cb = logged.headers["Location"]
    assert cb.startswith(query["redirect_uri"] + "?")
    params = parse_qs(urlsplit(cb).query)
    assert params["state"] == [query["state"]]
    token = requests.post(
        base + "/realms/hyperlooms/protocol/openid-connect/token",
        headers=headers,
        data={
            "client_id": query["client_id"],
            "grant_type": "authorization_code",
            "redirect_uri": query["redirect_uri"],
            "code_verifier": verifier,
            "code": params["code"][0],
        },
        timeout=10,
    )
    assert token.status_code == 200, token.status_code

    def decoded(key):
        return json.loads(base64.urlsafe_b64decode(token.json()[key].split(".")[1] + "==="))

    access = decoded("access_token")
    assert "hyperlooms-api" in access["aud"] and access["iss"] == issuer and access["sub"]
    assert {"jobs:read", "jobs:write"}.issubset(access["scope"].split())
    assert decoded("id_token")["nonce"] == query["nonce"]
    print("PKCE login, token, nonce, sub, API audience and scopes OK")
    print(docker("stats", "--no-stream", "--format", "{{.MemUsage}}", auth))

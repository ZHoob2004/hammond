"""Exercise real Chromium against a production image via a test-only HTTPS proxy.

The backend is a fresh synthetic Docker container seeded by smoke.py. This
loopback listener deliberately emulates a trusted assertion source; never use
it as an authentication proxy for a real deployment.
"""
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import re
import ssl
import subprocess
import sys
import tempfile
from threading import Thread
from urllib.request import Request, urlopen

from playwright.sync_api import expect, sync_playwright

BACKEND = sys.argv[1]
PUBLIC = "https://127.0.0.1:3443"
EMAIL = "smoke@example.test"
PASSWORD = "smoke-test-only-password"
DRIVER = "proxy-driver@example.test"

HOP_HEADERS = {
    "connection", "proxy-connection", "keep-alive", "transfer-encoding",
    "te", "trailer", "upgrade", "proxy-authenticate", "proxy-authorization",
    "content-length",
}
IDENTITY_HEADERS = {"remote-user", "remote-email", "remote-groups", "remote-name"}


def backend_request(path, body=None, token=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = token
    data = json.dumps(body).encode() if body is not None else None
    request = Request(f"http://{BACKEND}:3000{path}", data=data, headers=headers)
    with urlopen(request, timeout=20) as response:
        return json.loads(response.read())


class FixtureProxy(BaseHTTPRequestHandler):
    def log_message(self, *_):
        # Do not log request headers, paths, or credentials.
        pass

    def forward(self):
        headers = {k: v for k, v in self.headers.items()
                   if k.lower() not in HOP_HEADERS | IDENTITY_HEADERS}
        identity = self.server.identity
        if identity is not None:
            headers["Remote-User"], headers["Remote-Email"] = identity
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        conn = http.client.HTTPConnection(BACKEND, 3000, timeout=20)
        try:
            conn.request(self.command, self.path, body=body or None, headers=headers)
            response = conn.getresponse()
            payload = response.read()
            self.send_response(response.status)
            for key, value in response.getheaders():
                if key.lower() not in HOP_HEADERS:
                    self.send_header(key, value)
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            if self.command != "HEAD":
                self.wfile.write(payload)
        finally:
            conn.close()

    do_GET = do_POST = do_PUT = do_DELETE = do_HEAD = do_OPTIONS = forward


def main():
    # Add an unrelated ordinary user for the account-switch regression.
    login = backend_request("/api/login", {"email": EMAIL, "password": PASSWORD})
    backend_request("/api/register", {
        "email": DRIVER, "name": "Proxy driver", "password": PASSWORD, "role": 1,
    }, login["token"])

    with tempfile.TemporaryDirectory() as directory:
        key, cert = Path(directory) / "key.pem", Path(directory) / "cert.pem"
        subprocess.run([
            "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
            "-keyout", str(key), "-out", str(cert), "-days", "1",
            "-subj", "/CN=127.0.0.1", "-addext", "subjectAltName=IP:127.0.0.1",
        ], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        server = ThreadingHTTPServer(("127.0.0.1", 3443), FixtureProxy)
        server.identity = ("ci-admin", EMAIL)
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(cert, key)
        server.socket = tls.wrap_socket(server.socket, server_side=True)
        thread = Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            with sync_playwright() as p:
                browser = p.chromium.launch()
                context = browser.new_context(
                    base_url=PUBLIC, ignore_https_errors=True,
                    viewport={"width": 1440, "height": 900}, locale="en-US",
                )
                context.set_default_timeout(15000)
                page = context.new_page()
                def session_response(response):
                    return response.url.endswith("/api/auth/browser/session") and response.ok

                # The application opens directly without a login form.
                with page.expect_response(session_response) as initial:
                    page.goto("/")
                admin = initial.value.json()
                assert admin["authMethod"] == "proxy" and admin["role"] == "ADMIN"
                assert admin["email"] == EMAIL
                assert not any(k in admin for k in ("token", "refreshToken"))
                expect(page.get_by_text("Your Vehicles", exact=True)).to_be_visible()
                expect(page.get_by_text("CI sedan - CI-001", exact=True)).to_be_visible()
                assert page.evaluate("localStorage.getItem('auth.currentUser')") is None
                assert not any("hammond_" in cookie["name"] for cookie in context.cookies())
                # A reload must establish the same context from trusted headers.
                with page.expect_response(session_response) as reloaded:
                    page.reload()
                assert reloaded.value.json()["sessionId"] == admin["sessionId"]

                # A changed assertion for an unlinked account is denied
                # before the session-context comparison. A GET must not
                # enroll that account or fall back to the old admin.
                server.identity = ("ci-driver", DRIVER)
                old_headers = {"X-Hammond-Session": admin["sessionId"]}
                rejected = page.request.get("/api/me", headers=old_headers)
                assert rejected.status == 403, f"Unlinked assertion: {rejected.status}"
                assert rejected.json()["code"] == "proxy_link_required", rejected.json()
                with page.expect_response(session_response) as switched:
                    page.goto("/")
                driver = switched.value.json()
                assert driver["email"] == DRIVER and driver["role"] == "USER"
                assert driver["sessionId"] != admin["sessionId"]
                # Now the second account is linked. The old context must
                # still fail, this time specifically as an identity mismatch.
                stale = page.request.get("/api/me", headers=old_headers)
                assert stale.status == 409, f"Stale context after linking: {stale.status}"
                expect(page.get_by_text("Your Vehicles", exact=True)).to_be_visible()
                expect(page.get_by_text("CI sedan - CI-001", exact=True)).to_have_count(0)
                driver_headers = {"X-Hammond-Session": driver["sessionId"]}
                assert page.request.get("/api/me", headers=driver_headers).status == 200
                assert page.request.post("/api/settings",
                    headers={**driver_headers, "X-Hammond-CSRF": "1", "Origin": PUBLIC},
                    data={"currency": "USD", "distanceUnit": 0}).status == 403

                page.get_by_text("Sign out at proxy", exact=True).click()
                expect(page.get_by_text("Your login is managed by the authentication proxy.", exact=False)).to_be_visible()
                # Upstream logout removes the assertion. A spoofed identity
                # supplied by a browser is stripped by this fixture proxy.
                server.identity = None
                assert page.request.get("/api/me", headers={
                    **driver_headers, "Remote-User": "ci-admin", "Remote-Email": EMAIL,
                }).status == 401
                page.goto("/")
                expect(page).to_have_url(re.compile(r"/login\?"))
                page.locator('input[name="username"]').fill(EMAIL)
                page.locator('input[name="password"]').fill(PASSWORD)
                page.locator('button[type="submit"]').click()
                expect(page.get_by_text("CI sedan - CI-001", exact=True)).to_be_visible()
                assert any(cookie["name"] == "__Host-hammond_access" and cookie["httpOnly"] and cookie["secure"]
                           for cookie in context.cookies())
                context.close()
                browser.close()
                print("Trusted proxy production-image browser regression passed")
        finally:
            server.shutdown()
            server.server_close()
            thread.join(timeout=5)


if __name__ == "__main__":
    main()

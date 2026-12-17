"""Run a credential-free cross-origin check in a disposable Chromium profile."""
from http.server import BaseHTTPRequestHandler, HTTPServer
import os
from pathlib import Path
import re
import secrets
import signal
import subprocess
import tempfile
import time

# Keep the same target sequence and time budget as ISPing's browser check.
PAGE = b"""<!doctype html><meta charset="utf-8"><script>
(async () => {
  let result = 'failed';
  for (const path of ['/favicon.ico', '/favicon.ico', '/']) {
    try {
      await fetch('https://api.anthropic.com' + path + '?x=' + Math.random().toString(36).slice(2,9),
        {cache:'no-store', mode:'no-cors', credentials:'omit', signal:AbortSignal.timeout(6000)});
      result = 'ok';
      break;
    } catch (e) {}
  }
  await fetch(location.pathname + '/' + result + '/' + Intl.DateTimeFormat().resolvedOptions().timeZone,
              {method:'POST'});
})();
</script>"""
token = "/" + secrets.token_hex(24)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.path != token:
            return self.send_error(404)
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.send_header("Referrer-Policy", "no-referrer")
        self.end_headers()
        self.wfile.write(PAGE)

    def do_POST(self):
        match = re.fullmatch(token + r"/(ok|failed)/([a-zA-Z0-9_/+-]{1,80})", self.path)
        if not match:
            return self.send_error(404)
        self.server.result = " ".join(match.groups())
        self.send_response(204)
        self.end_headers()


def run():
    with tempfile.TemporaryDirectory() as profile, HTTPServer(("127.0.0.1", 0), Handler) as server:
        server.result = None
        server.timeout = 0.25
        env = dict(os.environ, HOME=profile)
        try:
            zone = Path("/tmp/cagex-zone").read_text().strip()
            if re.fullmatch(r"UTC|[A-Za-z]+(/[A-Za-z0-9_+-]+){1,2}", zone):
                env["TZ"] = zone
        except OSError:
            pass
        browser = subprocess.Popen([
            "chromium", "--headless", "--disable-background-networking", "--no-first-run",
            "--user-data-dir=" + profile, "http://127.0.0.1:%d%s" % (server.server_port, token),
        ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=env, start_new_session=True)
        try:
            until = time.monotonic() + 26
            while not server.result and time.monotonic() < until and browser.poll() is None:
                server.handle_request()
            return server.result or "unavailable"
        finally:
            if browser.poll() is None:
                browser.terminate()
                try:
                    browser.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    os.killpg(browser.pid, signal.SIGKILL)
                    browser.wait()


if __name__ == "__main__":
    print(run())

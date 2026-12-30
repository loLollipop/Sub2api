"""Exercise the origin's actual routes and disk buffering on loopback only."""

import http.client
import json
from pathlib import Path
import shutil
import socket
import subprocess
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

CONF = Path(__file__).resolve().parents[1] / "nginx"
LOOPBACK = "127.0.0.1"
PAYLOAD = json.dumps({"input": "x" * (1024 * 1024)}).encode()
DOWNLOAD = b"y" * (12 * 1024 * 1024)


class Upstream(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def do_POST(self):
        received = self.rfile.read(int(self.headers["Content-Length"]))
        self.send_response(401 if received == PAYLOAD else 400)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(b'{"error":"missing credentials"}')

    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Length", str(len(DOWNLOAD)))
        self.end_headers()
        self.wfile.write(DOWNLOAD)


def snippet(name):
    return (CONF / name).read_text(encoding="utf-8")


def config(port, upstream):
    origin = snippet("sub2api-origin")
    directives = origin[origin.index("    client_max_body_size"):origin.index("    include /etc/nginx/snippets/grafana")]
    for name in ("client_temp", "proxy_temp"):
        real = "/var/cache/nginx-sub2api/" + name
        assert directives.count(real + ";") == 1
        directives = directives.replace(real, name)
    routes = snippet("sub2api-backend-locations.conf").replace(
        "include /etc/nginx/snippets/sub2api-cors-proxy.conf;", snippet("sub2api-cors-proxy.conf")
    )
    policy = snippet("region-policy/server.conf").replace("/srv/www/sub2api-region-policy", "www")
    # This header is a test-only substitute for the trusted geo lookup.
    return f"""
daemon off;
worker_processes 1;
pid logs/nginx.pid;
error_log logs/error.log warn;
events {{ worker_connections 64; }}
http {{
    access_log off;
    client_body_temp_path default_client;
    proxy_temp_path default_proxy;
    fastcgi_temp_path fastcgi;
    uwsgi_temp_path uwsgi;
    scgi_temp_path scgi;
    {snippet("api-cors-map.conf")}
    map $http_x_test_region $sub2api_is_china {{ default 0; CN 1; }}
    upstream sub2api_prod {{ server {LOOPBACK}:{upstream}; }}
    server {{
        listen {LOOPBACK}:{port};
        {directives}
        client_body_buffer_size 8k;
        proxy_buffers 8 8k;
        proxy_buffer_size 8k;
        {routes}
        {policy}
        location / {{
            {snippet("region-policy/web-gate.conf")}
            return 200 "website";
        }}
    }}
}}
"""


def exercise(port, root):
    def request(path, body=None, region="CN"):
        conn = http.client.HTTPConnection(LOOPBACK, port, timeout=12)
        try:
            conn.request("POST" if body else "GET", path, body, {
                "Content-Type": "application/json", "X-Test-Region": region,
            })
            response = conn.getresponse()
            return response.status, response.getheader("Content-Type"), response.read()
        finally:
            conn.close()

    assert request("/")[0] == 451
    assert request("/", region="other")[0] == 200
    for route in ("/responses", "/v1/responses", "/v1/chat/completions"):
        status, mime, body = request(route, PAYLOAD)
        assert (status, mime, json.loads(body)) == (401, "application/json", {"error": "missing credentials"})
    print("Web 451/200 and three 1 MiB API requests (401 JSON) passed")
    log = root / "logs" / "error.log"

    # On Linux nginx unlinks temporary files immediately. Observe its buffer
    # diagnostics instead of relying on directory listings during a transfer.
    def spilled(name):
        return any("buffered to a temporary file" in line and name in line
                   for line in log.read_text(errors="replace").splitlines())

    assert spilled("client_temp"), "missing request spill"
    conn = http.client.HTTPConnection(LOOPBACK, port, timeout=15)
    try:
        conn.request("GET", "/v1/slow")
        response = conn.getresponse()
        for _ in range(100):
            if spilled("proxy_temp"):
                break
            time.sleep(0.05)
        assert response.status == 200 and response.read() == DOWNLOAD
        assert spilled("proxy_temp"), "missing response spill"
    finally:
        conn.close()
    print("Request and response spill paths and 12 MiB response integrity passed")

    # Break only this disposable prefix after startup. nginx -t can itself
    # prepare directories, so a syntax check alone cannot catch a broken path.
    (root / "client_temp").rename(root / "disabled")
    (root / "client_temp").write_text("not a directory")
    assert request("/v1/responses", PAYLOAD)[0] == 500
    print("Broken temporary path reproduced HTTP 500")


def main():
    binary = shutil.which("nginx")
    if not binary:
        raise SystemExit("nginx must be on PATH")
    with tempfile.TemporaryDirectory(prefix="sub2api-nginx-") as prefix, \
            ThreadingHTTPServer((LOOPBACK, 0), Upstream) as backend:
        root = Path(prefix)
        (root / "logs").mkdir()
        (root / "www").mkdir()
        shutil.copyfile(CONF / "region-policy/__region_unavailable.html", root / "www/__region_unavailable.html")
        with socket.socket() as listener:
            listener.bind((LOOPBACK, 0))
            port = listener.getsockname()[1]
        (root / "nginx.conf").write_text(config(port, backend.server_port), encoding="utf-8")
        cmd = [binary, "-p", root.as_posix() + "/", "-c", "nginx.conf", "-e", "logs/error.log"]
        subprocess.run(cmd + ["-t"], cwd=root, check=True, timeout=10)
        threading.Thread(target=backend.serve_forever, daemon=True).start()
        proc = subprocess.Popen(cmd, cwd=root)
        try:
            for _ in range(100):
                if proc.poll() is not None:
                    raise RuntimeError("Nginx exited unexpectedly")
                try:
                    with socket.create_connection((LOOPBACK, port), timeout=0.2):
                        break
                except OSError:
                    time.sleep(0.05)
            else:
                raise RuntimeError("Nginx did not start")
            exercise(port, root)
        except Exception:
            print((root / "logs/error.log").read_text(errors="replace")[-1600:])
            raise
        finally:
            if proc.poll() is None:
                subprocess.run(cmd + ["-s", "quit"], cwd=root, timeout=10, check=True)
                proc.wait(timeout=15)
            backend.shutdown()


if __name__ == "__main__":
    main()

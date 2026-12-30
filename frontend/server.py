#!/usr/bin/env python3
"""
Local development server for Ventas ECOS frontend.
Serves static files on :5000 and reverse-proxies /api/* to the local Go backend (:8080)
so browser requests are same-origin (matching Netlify production behavior for HttpOnly cookies).
"""

from http.server import HTTPServer, SimpleHTTPRequestHandler
import os
import socket
import sys
import urllib.error
import urllib.request

BACKEND_ORIGIN = os.environ.get("BACKEND_ORIGIN", "http://localhost:8080").rstrip("/")


class DevProxyHandler(SimpleHTTPRequestHandler):
    def end_headers(self):
        self.send_header("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
        super().end_headers()

    def _proxy_api(self):
        target_url = f"{BACKEND_ORIGIN}{self.path}"
        content_length = int(self.headers.get("Content-Length", "0") or "0")
        body = self.rfile.read(content_length) if content_length > 0 else None

        forward_headers = {}
        for header in ("Content-Type", "Authorization", "Cookie", "X-CSRF-Token", "X-Idempotency-Key", "X-Request-ID", "Accept"):
            val = self.headers.get(header)
            if val is not None:
                forward_headers[header] = val

        req = urllib.request.Request(target_url, data=body, headers=forward_headers, method=self.command)
        try:
            with urllib.request.urlopen(req, timeout=15) as resp:
                self._write_proxy_response(resp.status, resp.headers, resp.read())
        except urllib.error.HTTPError as err:
            self._write_proxy_response(err.code, err.headers, err.read())
        except Exception as exc:
            msg = f'{{"status":502,"message":"Backend unreachable: {exc}","code":"BAD_GATEWAY"}}'.encode("utf-8")
            self.send_response(502)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(msg)))
            self.end_headers()
            self.wfile.write(msg)

    def _write_proxy_response(self, status, headers, payload):
        self.send_response(status)
        for key, value in headers.items():
            lower = key.lower()
            if lower in ("transfer-encoding", "connection", "content-length"):
                continue
            self.send_header(key, value)
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        if payload:
            self.wfile.write(payload)

    def do_GET(self):
        if self.path.startswith("/api/"):
            return self._proxy_api()
        path_only = self.path.split("?", 1)[0]
        fs_path = self.translate_path(path_only)
        if not os.path.exists(fs_path) and os.path.exists("404.html"):
            with open("404.html", "rb") as f:
                data = f.read()
            self.send_response(404)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        return super().do_GET()

    def do_POST(self):
        if self.path.startswith("/api/"):
            return self._proxy_api()
        self.send_error(405)

    def do_PUT(self):
        if self.path.startswith("/api/"):
            return self._proxy_api()
        self.send_error(405)

    def do_DELETE(self):
        if self.path.startswith("/api/"):
            return self._proxy_api()
        self.send_error(405)

    def do_OPTIONS(self):
        if self.path.startswith("/api/"):
            return self._proxy_api()
        self.send_response(204)
        self.end_headers()


if __name__ == "__main__":
    os.chdir(os.path.dirname(os.path.abspath(__file__)))
    port = int(os.environ.get("PORT", "5000"))
    httpd = HTTPServer(("0.0.0.0", port), DevProxyHandler)

    try:
        local_ip = socket.gethostbyname(socket.gethostname())
    except Exception:
        local_ip = "127.0.0.1"

    print(f"Frontend dev server listening on http://localhost:{port} (LAN: http://{local_ip}:{port})")
    print(f"Proxying /api/* -> {BACKEND_ORIGIN}/api/*")

    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        print("\nServer stopped")
        sys.exit(0)

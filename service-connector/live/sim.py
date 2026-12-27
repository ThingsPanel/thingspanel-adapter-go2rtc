#!/usr/bin/env python3
"""Standard-library, read-only go2rtc /api/streams simulator."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/api/streams":
            self.send_error(404)
            return
        body = json.dumps({
            "camera01": {"producers": [{"url": "rtsp://simulated"}], "consumers": []},
            "camera02": {"producers": [], "consumers": [{"format": "rtsp"}]},
            "camera01-sd": {"producers": [], "consumers": []},
        }).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        pass


if __name__ == "__main__":
    print("sim-go2rtc listening on 0.0.0.0:1984")
    ThreadingHTTPServer(("0.0.0.0", 1984), Handler).serve_forever()

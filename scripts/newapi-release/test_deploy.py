"""Exercise real HAProxy routing with two local HTTP backends and fake Docker."""
import argparse
from contextlib import ExitStack
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import tempfile
import threading
import time
import unittest
from unittest.mock import patch
from urllib.parse import urlsplit

import deploy


HAPROXY = os.environ.get("HAPROXY") or shutil.which("haproxy")
OLD_REV = "a" * 40
NEW_REV = "b" * 40


def http_server(stack, revision, stream_end):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass

        def do_GET(self):
            path = urlsplit(self.path).path
            if path == "/stream":
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.end_headers()
                self.wfile.write(b"data: old\n\n")
                self.wfile.flush()
                if stream_end.wait(5):
                    self.wfile.write(b"data: done\n\n")
                return
            if path == "/v1/models" and self.headers.get("Authorization") == "Bearer test-token":
                data = {"data": [{"id": "test-model"}]}
            else:
                data = {"success": True, "data": {"version": f"sha-{revision[:12]}"}}
            body = json.dumps(data).encode()
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    stack.callback(server.server_close)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    stack.callback(server.shutdown)
    return server.server_port


@unittest.skipUnless(HAPROXY, "HAProxy executable unavailable")
class CutoverTest(unittest.TestCase):
    def test_cutover_and_verification_rollback(self):
        for reject_candidate in (False, True):
            with self.subTest(reject_candidate=reject_candidate), ExitStack() as stack:
                root = Path(stack.enter_context(tempfile.TemporaryDirectory(dir="/tmp")))
                mapping = root / "active.map"
                mapping.write_text("active legacy\n")
                finish = threading.Event()
                old_port = http_server(stack, OLD_REV, finish)
                blue_port = http_server(stack, NEW_REV, finish)
                with socket.socket() as reservation:
                    reservation.bind(("127.0.0.1", 0))
                    proxy_port = reservation.getsockname()[1]
                config = (Path(__file__).with_name("haproxy.cfg").read_text()
                          .replace("/opt/new-api/blue-green", str(root))
                          .replace("bind :13000", f"bind 127.0.0.1:{proxy_port}")
                          .replace("127.0.0.1:3000", f"127.0.0.1:{old_port}")
                          .replace("127.0.0.1:13001", f"127.0.0.1:{blue_port}"))
                config_file = root / "haproxy.cfg"
                config_file.write_text(config)
                subprocess.run([HAPROXY, "-c", "-f", str(config_file)], check=True,
                               capture_output=True)
                proxy = subprocess.Popen([HAPROXY, "-db", "-f", str(config_file)],
                                         stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                stack.callback(proxy.wait, 5)
                stack.callback(proxy.terminate)
                for _ in range(50):
                    if (root / "admin.sock").exists():
                        break
                    time.sleep(0.05)

                connection = HTTPConnection("127.0.0.1", proxy_port, timeout=3)
                stack.callback(connection.close)
                connection.request("GET", "/stream")
                stream = connection.getresponse()
                self.assertEqual(stream.readline(), b"data: old\n")
                marker = root / "active"
                stopped = []
                old_running = True

                def docker(*args, **kwargs):
                    nonlocal old_running
                    if args[:2] == ("docker", "ps"):
                        return ""
                    self.assertEqual(args[:3], ("docker", "stop", "--timeout"))
                    self.assertLessEqual(int(args[3]), 60)
                    self.assertFalse(marker.exists())
                    stopped.append(args[4])
                    if args[4] == "old-id":
                        old_running = False
                        self.assertEqual(stream.readline(), b"\n")
                        self.assertEqual(stream.readline(), b"data: done\n")
                    return ""

                def ingress(_, revision):
                    if reject_candidate and revision == NEW_REV:
                        raise RuntimeError("candidate missing from a public ingress")
                    if revision == NEW_REV:
                        self.assertTrue(deploy.active_requests("legacy"))
                        finish.set()

                real_origin = deploy.origin
                stack.enter_context(patch.multiple(deploy, ROOT=root, MAP=mapping,
                                                   PORTS={"legacy": old_port, "blue": blue_port}))
                stack.enter_context(patch.object(deploy, "origin",
                                                 lambda port: real_origin(proxy_port if port == 13000 else port)))
                stack.enter_context(patch.object(deploy, "run", docker))
                stack.enter_context(patch.object(deploy, "inspect", lambda _: {
                    "Id": "old-id", "Config": {"Labels": {deploy.LABEL: OLD_REV}},
                    "State": {"Running": old_running},
                    "HostConfig": {"RestartPolicy": {"Name": "unless-stopped"}},
                }))
                stack.enter_context(patch.object(deploy, "stage", return_value=marker))
                stack.enter_context(patch.object(deploy, "logs_include", return_value=True))
                stack.enter_context(patch.object(deploy, "check_ingress", ingress))
                args = argparse.Namespace(image="test", revision=NEW_REV, ingress=["test"])
                if reject_candidate:
                    with self.assertRaisesRegex(RuntimeError, "previous instance restored"):
                        deploy.release(args, "test-token")
                    self.assertEqual(stopped, ["new-api-blue"])
                    self.assertTrue(old_running)
                    self.assertFalse(marker.exists())
                    deploy.check(real_origin(proxy_port), OLD_REV, "test-token")
                    finish.set()
                else:
                    deploy.release(args, "test-token")
                    self.assertEqual(stopped, ["old-id"])
                    self.assertEqual(marker.read_text(), NEW_REV + "\n")
                    deploy.check(real_origin(proxy_port), NEW_REV, "test-token")
                self.assertFalse((root / "pending.json").exists())


if __name__ == "__main__":
    unittest.main()

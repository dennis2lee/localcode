# Two servers for the macOS window run: a scripted OpenAI-compatible model
# whose every answer is one link, and the page that link points at, which
# records each request it gets.
#
#   python3 servers.py <model port> <page port> <token> <out dir>
import http.server
import json
import sys
import threading

model_port, page_port, token, out = int(sys.argv[1]), int(sys.argv[2]), sys.argv[3], sys.argv[4]
link = "http://127.0.0.1:%d/clicked-%s" % (page_port, token)
reply = "Open [the callback page](%s) to finish." % link


class Model(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def do_POST(self):
        self.rfile.read(int(self.headers.get("Content-Length") or 0))
        if not self.path.endswith("/chat/completions"):
            self.send_response(404)
            self.end_headers()
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        for chunk in (
            {"choices": [{"delta": {"content": reply}}]},
            {"choices": [{"delta": {}, "finish_reason": "stop"}], "usage": {"prompt_tokens": 10, "completion_tokens": 5}},
        ):
            self.wfile.write(("data: %s\n\n" % json.dumps(chunk)).encode())
        self.wfile.write(b"data: [DONE]\n\n")
        with open(out + "/model.log", "a") as f:
            f.write("answered\n")


class Page(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def do_GET(self):
        with open(out + "/page.log", "a") as f:
            f.write("%s %s\n" % (self.path, self.headers.get("User-Agent", "")))
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.end_headers()
        self.wfile.write(b"<title>callback</title>reached")


for port, handler in ((model_port, Model), (page_port, Page)):
    srv = http.server.ThreadingHTTPServer(("127.0.0.1", port), handler)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
print("servers on %d and %d" % (model_port, page_port), flush=True)
threading.Event().wait()

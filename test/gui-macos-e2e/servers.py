# Two servers for the macOS window run: a scripted OpenAI-compatible model
# whose every answer is one link, and the page that link points at, which
# records each request it gets. A translation (the right-click menu's
# Translate) is answered TRANSLATED[<the text>] instead, and the text is
# written to model.log as "translate: <text>".
#
#   python3 servers.py <model port> <page port> <token> <out dir>
import http.server
import json
import re
import sys
import threading

model_port, page_port, token, out = int(sys.argv[1]), int(sys.argv[2]), sys.argv[3], sys.argv[4]
link = "http://127.0.0.1:%d/clicked-%s" % (page_port, token)
reply = "Open [the callback page](%s) to finish." % link


class Model(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        if not self.path.endswith("/chat/completions"):
            self.send_response(404)
            self.end_headers()
            return
        answer, note = reply, "answered"
        try:
            msgs = json.loads(raw).get("messages") or []
        except ValueError:
            msgs = []
        def text_of(m):  # a message's content, a string or a list of parts
            c = m.get("content")
            if isinstance(c, list):
                return "".join(p.get("text") or "" for p in c if isinstance(p, dict))
            return c if isinstance(c, str) else ""

        system = " ".join(text_of(m) for m in msgs if m.get("role") == "system")
        if system.startswith("You translate text into"):
            user = [text_of(m) for m in msgs if m.get("role") == "user"]
            found = re.search(r"<text>(.*?)</text>", user[-1] if user else "", re.S)
            text = found.group(1).strip() if found else ""
            answer, note = "TRANSLATED[%s]" % text, "translate: %s" % text.replace("\n", "\\n")
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        for chunk in (
            {"choices": [{"delta": {"content": answer}}]},
            {"choices": [{"delta": {}, "finish_reason": "stop"}], "usage": {"prompt_tokens": 10, "completion_tokens": 5}},
        ):
            self.wfile.write(("data: %s\n\n" % json.dumps(chunk)).encode())
        self.wfile.write(b"data: [DONE]\n\n")
        with open(out + "/model.log", "a") as f:
            f.write(note + "\n")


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

"""Tamil/Tanglish speech-to-text sidecar for VoiGent: parakeet-tamil-kili (ONNX, CPU).

Weights: CC BY-SA 4.0 (legal review before shipping); code: Apache-2.0.
POST /stt  body = raw int16 mono PCM at 16 kHz  ->  UTF-8 transcript. Localhost only.
Usage: python scripts/kili_server.py [--port 8093] [--threads 2]
"""
import argparse, threading, time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import numpy as np
from kili.infer.onnx_run import OnnxASR

ap = argparse.ArgumentParser()
ap.add_argument("--port", type=int, default=8093)
ap.add_argument("--threads", type=int, default=2)
ap.add_argument("--dir", default="models/stt/kili/onnx")
a = ap.parse_args()

asr = OnnxASR(a.dir, a.threads, "int8", "np")
lock = threading.Lock()  # one decode at a time (CPU budget)
asr.transcribe(np.zeros(16000, dtype=np.float32))  # warm up


class H(BaseHTTPRequestHandler):
    def do_GET(self):  # /health
        self.send_response(200); self.end_headers(); self.wfile.write(b"ok")

    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        x = np.frombuffer(raw, dtype=np.int16).astype(np.float32) / 32768.0
        t = time.perf_counter()
        with lock:
            text = asr.transcribe(x) if len(x) > 1600 else ""
        body = text.encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "text/plain; charset=utf-8")
        self.send_header("X-Decode-Seconds", f"{time.perf_counter() - t:.3f}")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


print(f"Tamil STT (parakeet-tamil-kili) on 127.0.0.1:{a.port}", flush=True)
ThreadingHTTPServer(("127.0.0.1", a.port), H).serve_forever()

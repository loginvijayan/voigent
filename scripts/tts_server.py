"""Tamil TTS sidecar for VoiGent (internal testing).

Model: facebook/mms-tts-tam (VITS, CC-BY-NC-4.0) -> INTERNAL TESTING ONLY, never
in prospect demos or the product (LOCAL_FIRST §3.2, §12.4). Indic Parler-TTS
(Apache-2.0) replaces it once Hugging Face access is granted.

Serves POST /tts (body = UTF-8 text) -> raw int16 mono PCM at 24 kHz on 127.0.0.1.
Usage: python scripts/tts_server.py [--port 8092] | --say "text" --out file.wav
"""
import argparse, io, sys, time, wave
from http.server import BaseHTTPRequestHandler, HTTPServer

import numpy as np
import torch
from scipy.signal import resample_poly
from transformers import VitsModel, AutoTokenizer

MODEL = "facebook/mms-tts-tam"
OUT_RATE = 24000

torch.set_num_threads(2)
tok = AutoTokenizer.from_pretrained(MODEL)
model = VitsModel.from_pretrained(MODEL).eval()
SR = model.config.sampling_rate  # 16000


def synth(text: str) -> np.ndarray:
    inputs = tok(text, return_tensors="pt")
    if inputs["input_ids"].shape[-1] == 0:
        return np.zeros(0, dtype=np.int16)
    torch.manual_seed(0)  # fixed seed: consistent voice across clips (CA-L-B11)
    with torch.no_grad():
        wav = model(**inputs).waveform[0].numpy()
    wav = resample_poly(wav, OUT_RATE, SR)
    return (np.clip(wav, -1, 1) * 32767).astype(np.int16)


class H(BaseHTTPRequestHandler):
    def do_GET(self):  # /health
        self.send_response(200); self.end_headers(); self.wfile.write(b"ok")

    def do_POST(self):
        text = self.rfile.read(int(self.headers.get("Content-Length", 0))).decode("utf-8")
        pcm = synth(text).tobytes()
        self.send_response(200)
        self.send_header("Content-Type", "application/octet-stream")
        self.send_header("Content-Length", str(len(pcm)))
        self.end_headers()
        self.wfile.write(pcm)

    def log_message(self, *a):
        pass


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--port", type=int, default=8092)
    ap.add_argument("--say")
    ap.add_argument("--out", default="/tmp/ta.wav")
    a = ap.parse_args()
    if a.say:
        t = time.time()
        pcm = synth(a.say)
        dt = time.time() - t
        with wave.open(a.out, "wb") as w:
            w.setnchannels(1); w.setsampwidth(2); w.setframerate(OUT_RATE); w.writeframes(pcm.tobytes())
        print(f"synth {dt:.2f}s for {len(pcm)/OUT_RATE:.2f}s audio (RTF {dt/(len(pcm)/OUT_RATE):.2f}) -> {a.out}")
        sys.exit(0)
    print(f"Tamil TTS (MMS, internal only) on 127.0.0.1:{a.port}", flush=True)
    HTTPServer(("127.0.0.1", a.port), H).serve_forever()

#!/usr/bin/env bash
# Downloads VoiGent's local open-source models into models/ and records SHA-256
# checksums in models/MANIFEST.sha256 (first run) or verifies them (later runs).
# Usage: scripts/models.sh [group...]   groups: llm vad stt-en stt-stream lid tts-en all (default: all)
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=models
MANIFEST=$ROOT/MANIFEST.sha256
mkdir -p "$ROOT"
touch "$MANIFEST"

# group|subdir|url   (licences: see docs/LOCAL_FIRST.md §3.2; record training-data terms in docs/bench/licences.md)
MODELS='
llm|llm|https://huggingface.co/unsloth/Qwen3-1.7B-GGUF/resolve/main/Qwen3-1.7B-Q4_K_M.gguf
llm|llm|https://huggingface.co/unsloth/Qwen3-4B-Instruct-2507-GGUF/resolve/main/Qwen3-4B-Instruct-2507-Q4_K_M.gguf
vad|vad|https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/silero_vad.onnx
stt-en|stt|https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/sherpa-onnx-moonshine-base-en-int8.tar.bz2
stt-stream|stt|https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/sherpa-onnx-streaming-zipformer-en-2023-06-26.tar.bz2
lid|lid|https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/sherpa-onnx-whisper-tiny.tar.bz2
tts-en|tts|https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/kokoro-multi-lang-v1_0.tar.bz2
'

want="${*:-all}"

echo "$MODELS" | while IFS='|' read -r group sub url; do
  [ -z "$group" ] && continue
  case " $want " in *" all "*|*" $group "*) ;; *) continue ;; esac
  dir=$ROOT/$sub; file=$dir/${url##*/}
  mkdir -p "$dir"
  if [ ! -f "$file" ]; then
    echo "↓ $file"
    curl -fL --retry 3 -C - -o "$file.part" "$url"
    mv "$file.part" "$file"
  fi
  sum=$(shasum -a 256 "$file" | cut -d' ' -f1)
  rec=$(grep "  $file\$" "$MANIFEST" | cut -d' ' -f1 || true)
  if [ -z "$rec" ]; then
    echo "$sum  $file" >> "$MANIFEST"; echo "✓ recorded $file"
  elif [ "$rec" != "$sum" ]; then
    echo "✗ CHECKSUM MISMATCH $file" >&2; exit 1
  else
    echo "✓ verified $file"
  fi
  case "$file" in *.tar.bz2)
    out="${file%.tar.bz2}"; [ -d "$out" ] || tar -xjf "$file" -C "$dir" ;;
  esac
done

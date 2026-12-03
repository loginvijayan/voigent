.PHONY: build test vet chat serve tidy llm local-chat local-voice models tts-ta stt-ta

CONFIG ?= config/business.example.yaml

build:
	go build -o bin/voigent ./cmd/voigent

test:
	go test -race ./internal/... ./cmd/...

vet:
	gofmt -l cmd internal | (! grep .) && go vet ./cmd/... ./internal/...

chat: build
	./bin/voigent chat -config $(CONFIG) -v

serve: build
	./bin/voigent serve -config $(CONFIG)

tidy:
	go mod tidy

LLAMA ?= third_party/llama.cpp/build/bin/llama-server
LLM_MODEL ?= models/llm/Qwen3-1.7B-Q4_K_M.gguf

models:
	scripts/models.sh

# Local LLM for understanding (D-024). Runs in the foreground; use a second terminal.
llm:
	$(LLAMA) -m $(LLM_MODEL) -t 3 -c 4096 --jinja --host 127.0.0.1 --port 8091

local-chat: build
	./bin/voigent local-chat -config $(CONFIG)

# Development voice loop (links GPL espeak-ng via sherpa-onnx; never released).
local-voice:
	go build -tags devspeech -o bin/voigent-dev ./cmd/voigent
	./bin/voigent-dev local-voice -config $(CONFIG)

# Tamil voice sidecar: MMS-TTS Tamil (CC-BY-NC, INTERNAL TESTING ONLY), localhost.
tts-ta:
	.tools/tts-venv/bin/python scripts/tts_server.py --port 8092

# Tamil/Tanglish STT sidecar: parakeet-tamil-kili ONNX (weights CC BY-SA 4.0), localhost.
stt-ta:
	.tools/kili-venv/bin/python scripts/kili_server.py --port 8093

# 23-llama-server: An LLM Inference Server Powered by llama.cpp with the OpenAI Responses API

A complete large language model inference service: goc calls the llama.cpp C API directly via `import Cpp` for inference,
and exposes the OpenAI [Responses API](https://platform.openai.com/docs/api-reference/responses) (`POST /v1/responses`),
so the official OpenAI SDK can connect and use it directly.

| File | Contents |
|---|---|
| `llama.goc` | llama.cpp bindings: contracts (`unsafe @contract`) to type C pointers, `Model` using `drop` to free C resources, `Begin`/`Next`/`End` for token-by-token generation |
| `llama_shim.h` | A few dozen lines of C glue: structs passed by value (`llama_*_params`, `llama_batch`), C string arrays for chat templates, sampler chain |
| `main.goc` | HTTP server (`net/http`, async handler), request parsing, streaming events (SSE), splitting reasoning content from main text |
| `run.sh`, `e2e.py` | Starts the server and runs end-to-end checks (using only the Python standard library) |

## Prerequisites

1. Install llama.cpp. Its headers, libraries, and pkg-config file `llama.pc` are required, and those of ggml (`ggml.pc`), which Homebrew installs with it as a separate package:

   ```bash
   brew install llama.cpp
   pkg-config --modversion llama ggml
   ```

   If building from source, `cmake --install` installs `llama.pc`; if installed elsewhere, add its directory to `PKG_CONFIG_PATH`. If the ggml headers and libraries were installed next to llama.cpp's, without a `ggml.pc`, delete the line `//goc:pkg-config ggml` in `llama.goc`.

2. Prepare a chat model in GGUF format. A small model is sufficient to run end-to-end, such as Qwen3-0.6B on Hugging Face (`Qwen/Qwen3-0.6B-GGUF`, ~0.6 GB).
   Any GGUF model with a chat template that llama.cpp can load will work.

## Running

```bash
bin/goc build -o llama-server examples/23-llama-server
./llama-server -model Qwen3-0.6B-Q8_0.gguf -name qwen3-0.6b
# llama-server: qwen3 0.6B Q8_0 as "qwen3-0.6b" on http://127.0.0.1:8080
```

| Flag | Default | Meaning |
|---|---|---|
| `-model` | `$LLAMA_MODEL` | GGUF file |
| `-addr` | `127.0.0.1:8080` | Listen address |
| `-name` | Filename | Model ID in the API |
| `-ctx` | 4096 | Context length (input + output tokens) |
| `-ngl` | -1 | Number of layers to offload to GPU (Metal, CUDA, …), -1 for all |
| `-max-tokens` | 1024 | Default limit when request omits `max_output_tokens` |
| `-temp` | 0.7 | Default temperature when request omits `temperature`, 0 for greedy decoding |
| `-v` | off | Show llama.cpp logs |

## Requests

```bash
curl http://127.0.0.1:8080/v1/responses -H 'Content-Type: application/json' -d '{
  "model": "qwen3-0.6b",
  "instructions": "You are a concise assistant.",
  "input": "What is goc?",
  "max_output_tokens": 512
}'
```

Streaming: add `"stream": true` to receive `text/event-stream` with events `response.created`, `response.in_progress`,
`response.output_item.added`, `response.output_text.delta` (one per text chunk), … through `response.completed`
(or `response.incomplete` if `max_output_tokens` is reached).

Using the OpenAI Python SDK:

```python
from openai import OpenAI

client = OpenAI(base_url="http://127.0.0.1:8080/v1", api_key="unused")
r = client.responses.create(model="qwen3-0.6b", input="Name three fruits.")
print(r.output_text)

with client.responses.stream(model="qwen3-0.6b", input="Tell me a joke.") as stream:
    for event in stream:
        if event.type == "response.output_text.delta":
            print(event.delta, end="", flush=True)
```

End-to-end check (starts the server, sends various requests, verifies protocol compliance):

```bash
LLAMA_MODEL=Qwen3-0.6B-Q8_0.gguf examples/23-llama-server/run.sh
```

## Supported Scope

- `input`: string, or list of messages (`role` in `user`, `assistant`, `system`, `developer`, `content` as a string or
  list of `input_text` parts); `instructions` is prepended as a system message.
- `max_output_tokens`, `temperature`, `top_p`, `stream`. Other fields are ignored.
- Output: a `message` item containing `output_text`; thinking models (Qwen3, DeepSeek-R1, etc., which emit
  `<think>…</think>` before the answer) also produce a `reasoning` item, emitted as `response.reasoning_text.delta` events when streaming.
- `usage` reports input and output token counts.
- Unsupported: tool calling (`tools`), non-text inputs such as images, `previous_response_id` (server does not persist conversations), structured outputs.

## Implementation Notes

- **C interop without `unsafe`**: raw pointers in `llama.h` are normally `unsafe.Ptr`; writing a contract for each used function
  types opaque handles as `*Cpp.llama_model` and "pointer + length" pairs as slices (`tokens []int32`, `buf []byte`), making call sites safe.
- **Owning C resources**: `Model` stores handles as raw `unsafe.Ptr` (borrows cannot outlive the creating function) and frees them in `drop`;
  methods convert back to a borrow via `unsafe(p.Raw())`, which is the only `unsafe` in this example.
- **One model context, one generation at a time**: handlers wait for the previous generation to finish before starting. The server runs on a single event loop
  and yields after generating each text chunk, so other connections (such as `/health`) still get served during generation.
  For concurrent generation, run one process per core or give each core its own context (`http.ServePerCore`).
- **Shared state**: handlers are `async func & Owned` and cannot borrow `main`'s variables; the model is stored in `shared.Var[Model]`
  and borrowed only for the scope of a single call.

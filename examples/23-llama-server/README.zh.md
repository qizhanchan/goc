# 23-llama-server：用 llama.cpp 推理、说 OpenAI Responses API 的服务器

一个完整的大模型推理服务：goc 通过 `import Cpp` 直接调用 llama.cpp 的 C API 做推理，
对外提供 OpenAI [Responses API](https://platform.openai.com/docs/api-reference/responses)（`POST /v1/responses`），
OpenAI 官方 SDK 可以直接连上来用。

| 文件 | 内容 |
|---|---|
| `llama.goc` | llama.cpp 的绑定：契约（`unsafe @contract`）给 C 指针定类型，`Model` 用 `drop` 释放 C 资源，逐 token 生成的 `Begin`/`Next`/`End` |
| `llama_shim.h` | 几十行 C 胶水：按值传的结构体（`llama_*_params`、`llama_batch`）、聊天模板要的 C 字符串数组、采样器链 |
| `main.goc` | HTTP 服务（`net/http`，异步 handler）、请求解析、流式事件（SSE）、思考内容和正文的拆分 |
| `run.sh`、`e2e.py` | 启动服务并跑端到端检查（只用 Python 标准库） |

## 准备

1. 安装 llama.cpp。需要它的头文件、库和 pkg-config 文件 `llama.pc`，以及 ggml 的这些文件（`ggml.pc`）。Homebrew 把 ggml 作为单独的包一起装上：

   ```bash
   brew install llama.cpp
   pkg-config --modversion llama ggml
   ```

   从源码构建的，`cmake --install` 会装上 `llama.pc`；装在别处时把它所在的目录加进 `PKG_CONFIG_PATH`。如果 ggml 的头文件和库跟 llama.cpp 装在一起、没有 `ggml.pc`，删掉 `llama.goc` 里的 `//goc:pkg-config ggml` 这一行。

2. 准备一个 GGUF 格式的聊天模型。小模型就够跑通，例如 Hugging Face 上的 Qwen3-0.6B（`Qwen/Qwen3-0.6B-GGUF`，约 0.6 GB）。
   llama.cpp 能加载、带聊天模板的 GGUF 模型都可以。

## 运行

```bash
bin/goc build -o llama-server examples/23-llama-server
./llama-server -model Qwen3-0.6B-Q8_0.gguf -name qwen3-0.6b
# llama-server: qwen3 0.6B Q8_0 as "qwen3-0.6b" on http://127.0.0.1:8080
```

| 参数 | 默认 | 含义 |
|---|---|---|
| `-model` | `$LLAMA_MODEL` | GGUF 文件 |
| `-addr` | `127.0.0.1:8080` | 监听地址 |
| `-name` | 文件名 | API 里的模型 id |
| `-ctx` | 4096 | 上下文长度（输入加输出的 token 数） |
| `-ngl` | -1 | 放到 GPU（Metal、CUDA……）上的层数，-1 是全部 |
| `-max-tokens` | 1024 | 请求不带 `max_output_tokens` 时的上限 |
| `-temp` | 0.7 | 请求不带 `temperature` 时的温度，0 是每次取最可能的 token |
| `-v` | 关 | 显示 llama.cpp 的日志 |

## 请求

```bash
curl http://127.0.0.1:8080/v1/responses -H 'Content-Type: application/json' -d '{
  "model": "qwen3-0.6b",
  "instructions": "You are a concise assistant.",
  "input": "What is goc?",
  "max_output_tokens": 512
}'
```

流式：加上 `"stream": true`，返回 `text/event-stream`，依次是 `response.created`、`response.in_progress`、
`response.output_item.added`、`response.output_text.delta`（每段文字一个）……直到 `response.completed`
（达到 `max_output_tokens` 时是 `response.incomplete`）。

用 OpenAI 的 Python SDK：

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

端到端检查（启动服务、发各种请求、核对协议）：

```bash
LLAMA_MODEL=Qwen3-0.6B-Q8_0.gguf examples/23-llama-server/run.sh
```

## 支持的范围

- `input`：字符串，或消息列表（`role` 为 `user`、`assistant`、`system`、`developer`，`content` 为字符串或
  `input_text` 片段的列表）；`instructions` 作为 system 消息。
- `max_output_tokens`、`temperature`、`top_p`、`stream`。其余字段忽略。
- 输出：一个 `message`，内容是 `output_text`；会思考的模型（Qwen3、DeepSeek-R1 等，在回答前写
  `<think>…</think>`）另有一个 `reasoning` 项，流式时是 `response.reasoning_text.delta` 事件。
- `usage` 给出输入、输出 token 数。
- 不支持：工具调用（`tools`）、图片等非文本输入、`previous_response_id`（服务器不保存对话）、结构化输出。

## 实现要点

- **C 互操作不写 `unsafe`**：`llama.h` 里的裸指针原本都是 `unsafe.Ptr`；每个用到的函数写一条契约，
  把不透明句柄写成 `*Cpp.llama_model`，把"指针加长度"写成切片（`tokens []int32`、`buf []byte`），调用就是安全的。
- **拥有 C 资源**：`Model` 把句柄存成裸指针 `unsafe.Ptr`（借用活不过创建它的函数），在 `drop` 里释放；
  方法里用 `unsafe(p.Raw())` 换回借用，这是这个例子里唯一的 `unsafe`。
- **一个模型上下文，一次一个生成**：handler 等前一个生成结束再开始。服务跑在一个事件循环上，
  每生成一段文字让出一次，所以生成期间别的连接（比如 `/health`）照常得到响应。
  要并发生成，可以每个核开一个进程，或者给每个核一个上下文（`http.ServePerCore`）。
- **共享状态**：handler 是 `async func & Owned`，不能借用 `main` 的变量；模型放在 `shared.Var[Model]` 里，
  每次只在一次调用的范围内借出。

// C glue between goc and llama.cpp's C API (llama.h). It keeps three
// things on the C side: structs passed by value (the *_params structs and
// llama_batch), the llama_chat_message array that llama_chat_apply_template
// takes, and building the sampler chain. Everything else goc calls directly.
#pragma once
#include <llama.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static bool goc_llama_verbose;

static void goc_llama_log(enum ggml_log_level level, const char* text, void* data) {
  (void)data;
  if (level >= GGML_LOG_LEVEL_ERROR) fputs(text, stderr);
}

// Keeps llama.cpp's log to errors (verbose: everything).
static inline void goc_llama_init(bool verbose) {
  goc_llama_verbose = verbose;
  if (!verbose) llama_log_set(goc_llama_log, NULL);
  llama_backend_init();
}

static bool goc_llama_quiet_progress(float progress, void* data) {
  (void)progress;
  (void)data;
  return true;  // keep loading
}

// Loads a GGUF model. n_gpu_layers < 0 offloads every layer (Metal, CUDA...).
static inline struct llama_model* goc_llama_load(const char* path, int32_t n_gpu_layers) {
  struct llama_model_params p = llama_model_default_params();
  if (n_gpu_layers >= 0) p.n_gpu_layers = n_gpu_layers;
  if (!goc_llama_verbose) p.progress_callback = goc_llama_quiet_progress;
  return llama_model_load_from_file(path, p);
}

// A context of n_ctx tokens, decoding up to n_ctx tokens per call.
static inline struct llama_context* goc_llama_context(struct llama_model* m, uint32_t n_ctx) {
  struct llama_context_params p = llama_context_default_params();
  p.n_ctx = n_ctx;
  p.n_batch = n_ctx;
  p.no_perf = true;
  return llama_init_from_model(m, p);
}

// Forgets everything the context has seen, for the next request.
static inline void goc_llama_reset(struct llama_context* ctx) {
  llama_memory_clear(llama_get_memory(ctx), true);
}

// Decodes n tokens at the end of the context.
static inline int32_t goc_llama_decode(struct llama_context* ctx, llama_token* tokens, int32_t n) {
  return llama_decode(ctx, llama_batch_get_one(tokens, n));
}

// A sampler: greedy when temp <= 0, else top-p then temperature.
static inline struct llama_sampler* goc_llama_sampler(float temp, float top_p, uint32_t seed) {
  struct llama_sampler* s = llama_sampler_chain_init(llama_sampler_chain_default_params());
  if (temp <= 0) {
    llama_sampler_chain_add(s, llama_sampler_init_greedy());
  } else {
    llama_sampler_chain_add(s, llama_sampler_init_top_p(top_p, 1));
    llama_sampler_chain_add(s, llama_sampler_init_temp(temp));
    llama_sampler_chain_add(s, llama_sampler_init_dist(seed));
  }
  return s;
}

// A conversation for llama_chat_apply_template: the messages own copies
// of their strings.
struct goc_chat {
  struct llama_chat_message* msgs;
  size_t n, cap;
};

static inline struct goc_chat* goc_chat_new(void) {
  return (struct goc_chat*)calloc(1, sizeof(struct goc_chat));
}

static inline int32_t goc_chat_add(struct goc_chat* c, const char* role, const char* content) {
  if (c->n == c->cap) {
    size_t cap = c->cap ? 2 * c->cap : 8;
    struct llama_chat_message* m =
        (struct llama_chat_message*)realloc(c->msgs, cap * sizeof(struct llama_chat_message));
    if (!m) return -1;
    c->msgs = m;
    c->cap = cap;
  }
  c->msgs[c->n].role = strdup(role);
  c->msgs[c->n].content = strdup(content);
  c->n++;
  return 0;
}

// Writes the prompt for the conversation in the model's chat template,
// ending with the assistant's turn. Returns its length; a result larger
// than len means buf was too small (call again with a larger one).
static inline int32_t goc_chat_apply(const struct goc_chat* c, const struct llama_model* m, char* buf, int32_t len) {
  return llama_chat_apply_template(llama_model_chat_template(m, NULL), c->msgs, c->n, true, buf, len);
}

static inline void goc_chat_free(struct goc_chat* c) {
  for (size_t i = 0; i < c->n; i++) {
    free((void*)c->msgs[i].role);
    free((void*)c->msgs[i].content);
  }
  free(c->msgs);
  free(c);
}

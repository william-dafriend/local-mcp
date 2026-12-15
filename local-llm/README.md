# local-llm

Small MCP server (Python 3 stdlib only, stdio) that lets Claude Code hand bounded tasks to the
local models served by the mesh-llm node (OpenAI-compatible API, default http://127.0.0.1:9337/v1).

Tools: `ask_local` (aliases auto, qwen4, coder, fast, gemma, kane, or a full model id) and `list_local_models`.
`kane` goes to the iPhone wired to olympus (Phone LLM app, Qwen3.5-4B, 8192-token context) at
olympus's tailnet address, port 8793; override with `LOCAL_LLM_KANE_URL`. It is for agents only: low-effort work that is not time-sensitive.
`ask_local` takes `files` (absolute or ~ paths, up to 400 KB each and 1 MB total) that the server reads
and appends to the prompt, so Claude passes paths instead of pasting text. The default model `auto`
uses gpt-oss:20b (zeus) when the mesh serves it, else `model: mesh`, which olympus's
`MESH_LLM_MODEL_PRIORITY` sends to Gemma when the prompt fits and to Qwen4 otherwise. The reply's
footer names the model that answered.
Override the endpoint with `LOCAL_LLM_BASE_URL`. On zeus the mesh only runs after `ai-mode on`.

Register per machine (user scope), pointing at that machine's k3s-cluster checkout:
    claude mcp add --scope user local-llm -- python3 -I <k3s-cluster>/pantheon/local-llm/server.py
Test: `python3 test_server.py`

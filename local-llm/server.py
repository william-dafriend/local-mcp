#!/usr/bin/env python3
"""MCP server (stdio, JSON-RPC 2.0) that hands bounded tasks to local models on the mesh-llm API."""
import json
import os
import sys
import time
import urllib.error
import urllib.request

BASE_URL = os.environ.get("LOCAL_LLM_BASE_URL", "http://127.0.0.1:9337/v1").rstrip("/")
# The iPhone 13 Pro Max on olympus's USB port (Phone LLM app), reached on olympus's tailnet address.
KANE_URL = os.environ.get("LOCAL_LLM_KANE_URL", "http://olympus.persian-prometheus.ts.net:8793/v1").rstrip("/")
KANE_MODEL = "Qwen3.5-4B (kane)"
# kane (the iPhone wired to olympus) runs an 8192-token context; about 3 characters per token leaves room for the answer.
KANE_MAX_INPUT_CHARS = 18000
TIMEOUT = 300
PROTOCOL_VERSION = "2025-06-18"

ALIASES = {
    "qwen4": "hf.co/bartowski/Qwen4-35B-A3B-GGUF:IQ4_XS",
    "coder": "hf.co/bartowski/Qwen4-35B-A3B-GGUF:IQ4_XS",
    "fast": "gpt-oss:20b",
    "gemma": "unsloth/gemma-4-12B-it-qat-GGUF:UD-Q4_K_XL",
}
# `auto` picks the first of these the mesh serves: zeus (fastest) when up, else the mesh's own
# routing, which olympus's MESH_LLM_MODEL_PRIORITY points at Gemma when the prompt fits, else Qwen4.
AUTO_PREFERENCE = ["gpt-oss:20b", "mesh"]

MAX_FILE_BYTES = 400 * 1024
MAX_TOTAL_FILE_BYTES = 1024 * 1024

NO_MESH = (
    "Local model mesh not reachable at " + BASE_URL + ". "
    "No mesh node on this machine; on zeus run `ai-mode on`."
)

TOOLS = [
    {
        "name": "ask_local",
        "description": (
            "Hand a bounded, self-contained task to a local model on the home mesh to save Claude usage. "
            "Good for: summarize/extract/classify/reformat text you supply, boilerplate, first-pass code for a "
            "well-specified function, bulk per-item jobs. "
            "Not for: judgment, multi-step reasoning, secrets, or large context. "
            "Pass file paths in `files` instead of pasting content: the local model reads text Claude never loads. "
            "Prefill is slow, so long inputs mean long waits (400 KB per file, 1 MB total). "
            "Always review the output; it can be wrong. "
            "Models: auto (default: fast when zeus is up, else the mesh picks: Gemma when the input fits its 8k window, else Qwen4), qwen4 (most capable, ~38 tok/s), coder (same Qwen4; olympus serves only Qwen4), "
            "fast (gpt-oss:20b, zeus in ai-mode only), gemma, or a full model id. "
            "kane: a 4B model on the iPhone wired to olympus (~10 tok/s, ~18,000 input characters at most), "
            "for low-effort work that is not time-sensitive: one-line rewrites, yes/no classification, short extraction, "
            "renaming. It is weak at reasoning and facts, and it takes one request at a time. "
            "Prompting kane: write the instruction in short, complete sentences with no abbreviations "
            "(clipped 'caveman' instructions made it break rules); put the key rule in the main clause as a "
            "positive filter and give each prohibition its own sentence; task data can be bullet points; always "
            "ask for brief output in an explicit format (e.g. 'One line per item: owner | task. No preamble.'); "
            "set max_tokens to fit the task (about 5 to classify, 60 for a one-line summary, 100 for a list), "
            "because writing the answer is what takes the time; check rules in code where you can."
        ),
        "inputSchema": {
            "type": "object",
            "properties": {
                "prompt": {"type": "string", "description": "Self-contained task. Input that lives in a file goes in `files`, not here."},
                "files": {
                    "type": "array", "items": {"type": "string"},
                    "description": "Absolute or ~ paths of text files the server reads and appends to the prompt.",
                },
                "model": {"type": "string", "description": "Alias (auto, qwen4, coder, fast, gemma, kane) or full model id.", "default": "auto"},
                "system": {"type": "string", "description": "Optional system prompt."},
                "max_tokens": {"type": "integer", "default": 1024},
                "reasoning_effort": {
                    "type": "string", "enum": ["none", "low", "medium", "high"], "default": "none",
                    "description": "How long the model thinks before answering. Thinking counts against max_tokens, so raise both together.",
                },
                "temperature": {"type": "number", "default": 0.2},
            },
            "required": ["prompt"],
        },
    },
    {
        "name": "list_local_models",
        "description": "List the models the local mesh serves right now, with the aliases ask_local accepts.",
        "inputSchema": {"type": "object", "properties": {}},
    },
]


class ToolError(Exception):
    pass


def http_json(path, payload=None, base=BASE_URL):
    data = None if payload is None else json.dumps(payload).encode()
    req = urllib.request.Request(
        base + path, data=data, headers={"Content-Type": "application/json"}
    )
    try:
        with urllib.request.urlopen(req, timeout=TIMEOUT) as resp:
            return json.loads(resp.read().decode())
    except urllib.error.HTTPError as e:
        body = e.read().decode(errors="replace")[:500]
        raise ToolError("Mesh returned HTTP %d: %s" % (e.code, body))
    except (urllib.error.URLError, ConnectionError, TimeoutError, OSError) as e:
        unreachable = NO_MESH if base == BASE_URL else (
            "kane (the phone) is not reachable at " + base + ". Is the iPhone plugged in to olympus, unlocked, "
            "and running Phone LLM? On olympus: ~/phone-llm/phone-llm-deploy."
        )
        raise ToolError(unreachable + " (" + str(getattr(e, "reason", e)) + ")")


def served_models():
    return [m["id"] for m in http_json("/models").get("data", [])]


def resolve_auto(ids):
    return next((m for m in AUTO_PREFERENCE if m in ids), None)


def read_files(paths):
    if not isinstance(paths, list) or not all(isinstance(p, str) and p for p in paths):
        raise ToolError("`files` must be a list of absolute or ~ paths.")
    prefill_note = "Prefill runs ~520 tok/s on olympus, so inputs this large mean minutes of waiting."
    blocks = []
    total = 0
    for path in paths:
        full = os.path.expanduser(path)
        if not os.path.isabs(full):
            raise ToolError("File path %r is not absolute. Use an absolute or ~ path." % path)
        try:
            size = os.path.getsize(full)
            if size > MAX_FILE_BYTES:
                raise ToolError(
                    "File %s is %d bytes, over the %d byte per-file limit. %s Send an excerpt instead."
                    % (path, size, MAX_FILE_BYTES, prefill_note)
                )
            total += size
            if total > MAX_TOTAL_FILE_BYTES:
                raise ToolError(
                    "Files total over %d bytes (1 MB) at %s. %s Send fewer files or excerpts."
                    % (MAX_TOTAL_FILE_BYTES, path, prefill_note)
                )
            with open(full, "rb") as f:
                text = f.read().decode("utf-8", errors="replace")
        except OSError as e:
            raise ToolError("Cannot read file %s: %s" % (path, e.strerror or e))
        fence = "```"
        while fence in text:
            fence += "`"
        blocks.append("%s\n%s\n%s\n%s" % (path, fence, text, fence))
    return "\n\n".join(blocks), total


def list_local_models(_args):
    ids = served_models()
    by_id = {}
    for alias, mid in ALIASES.items():
        by_id.setdefault(mid, []).append(alias)
    lines = []
    for mid in ids:
        al = ", ".join(by_id.get(mid, []))
        lines.append("- %s%s" % (mid, " (alias: %s)" % al if al else ""))
    if ids:
        auto = resolve_auto(ids)
        lines.append("- auto: %s" % ("currently " + auto if auto else "no preferred model is served"))
    return "\n".join(lines) or "The mesh is up but serves no models."


def ask_local(args):
    prompt = args.get("prompt")
    if not isinstance(prompt, str) or not prompt:
        raise ToolError("`prompt` is required.")
    name = args.get("model") or "auto"
    if name == "kane":
        return ask_kane(args, prompt)
    if name == "auto":
        model = resolve_auto(served_models()) or AUTO_PREFERENCE[-1]
    else:
        model = ALIASES.get(name, name)
    file_bytes = 0
    if args.get("files") is not None:
        file_text, file_bytes = read_files(args["files"])
        prompt += "\n\n" + file_text
    messages = []
    if args.get("system"):
        messages.append({"role": "system", "content": args["system"]})
    messages.append({"role": "user", "content": prompt})
    payload = {
        "model": model,
        "messages": messages,
        "max_tokens": int(args.get("max_tokens", 1024)),
        "temperature": float(args.get("temperature", 0.2)),
        # Off by default: the qwen4 and gemma reasoning modes spend a small max_tokens budget
        # thinking and return no answer. Every served model accepts "none".
        "reasoning_effort": args.get("reasoning_effort") or "none",
        "stream": False,
    }
    start = time.time()
    try:
        resp = http_json("/chat/completions", payload)
    except ToolError as e:
        if "HTTP 4" in str(e) or "HTTP 5" in str(e):
            try:
                ids = served_models()
            except ToolError:
                raise e
            if model not in ids:
                raise ToolError(
                    "Model %r is not served by the mesh. Served: %s. Aliases: %s."
                    % (model, ", ".join(ids), ", ".join(ALIASES))
                )
        raise
    elapsed = time.time() - start
    try:
        message = resp["choices"][0]["message"]
        text = message.get("content") or ""
    except (KeyError, IndexError, TypeError):
        raise ToolError("Unexpected mesh response: " + json.dumps(resp)[:500])
    if not text.strip() and (message.get("reasoning_content") or message.get("reasoning")):
        raise ToolError(
            "%s spent all %d max_tokens on reasoning and wrote no answer. "
            "Raise max_tokens or lower reasoning_effort." % (model, payload["max_tokens"])
        )
    usage = resp.get("usage") or {}
    footer = "[%s | %s prompt + %s completion tokens | %.1fs%s]" % (
        resp.get("model") or model,
        usage.get("prompt_tokens", "?"),
        usage.get("completion_tokens", "?"),
        elapsed,
        " | %d file bytes sent" % file_bytes if file_bytes else "",
    )
    return text.strip() + "\n\n" + footer


def ask_kane(args, prompt):
    if args.get("files") is not None:
        file_text, _ = read_files(args["files"])
        prompt += "\n\n" + file_text
    if len(prompt) + len(args.get("system") or "") > KANE_MAX_INPUT_CHARS:
        raise ToolError(
            "Input is over kane's %d-character limit (8192-token context). "
            "Send an excerpt, or use qwen4." % KANE_MAX_INPUT_CHARS
        )
    messages = [{"role": "system", "content": args["system"]}] if args.get("system") else []
    messages.append({"role": "user", "content": prompt})
    payload = {
        "model": "kane",
        "messages": messages,
        "max_tokens": int(args.get("max_tokens", 1024)),
        "temperature": float(args.get("temperature", 0.2)),
        "stream": False,
    }
    start = time.time()
    resp = http_json("/chat/completions", payload, base=KANE_URL)
    try:
        text = resp["choices"][0]["message"].get("content") or ""
    except (KeyError, IndexError, TypeError):
        raise ToolError("Unexpected kane response: " + json.dumps(resp)[:500])
    usage = resp.get("usage") or {}
    return text.strip() + "\n\n[%s | %s prompt + %s completion tokens | %.1fs]" % (
        KANE_MODEL, usage.get("prompt_tokens", "?"), usage.get("completion_tokens", "?"), time.time() - start)


HANDLERS = {"ask_local": ask_local, "list_local_models": list_local_models}


def handle(msg):
    method = msg.get("method")
    mid = msg.get("id")
    params = msg.get("params") or {}
    is_request = "id" in msg

    if method == "initialize":
        return {
            "protocolVersion": params.get("protocolVersion", PROTOCOL_VERSION),
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "local-llm", "version": "1.0.0"},
        }
    if method == "ping":
        return {}
    if method == "tools/list":
        return {"tools": TOOLS}
    if method == "tools/call":
        name = params.get("name")
        if name not in HANDLERS:
            raise RpcError(-32602, "Unknown tool: %s" % name)
        try:
            text = HANDLERS[name](params.get("arguments") or {})
            return {"content": [{"type": "text", "text": text}]}
        except ToolError as e:
            return {"content": [{"type": "text", "text": str(e)}], "isError": True}
        except (ValueError, TypeError) as e:
            return {"content": [{"type": "text", "text": "Bad arguments: %s" % e}], "isError": True}
    if not is_request:
        return None  # notifications (e.g. notifications/initialized) need no reply
    raise RpcError(-32601, "Method not found: %s" % method)


class RpcError(Exception):
    def __init__(self, code, message):
        super().__init__(message)
        self.code = code


def send(obj):
    sys.stdout.write(json.dumps(obj) + "\n")
    sys.stdout.flush()


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            msg = json.loads(line)
        except json.JSONDecodeError:
            send({"jsonrpc": "2.0", "id": None, "error": {"code": -32700, "message": "Parse error"}})
            continue
        if not isinstance(msg, dict):
            send({"jsonrpc": "2.0", "id": None, "error": {"code": -32600, "message": "Invalid Request"}})
            continue
        try:
            result = handle(msg)
        except RpcError as e:
            if "id" in msg:
                send({"jsonrpc": "2.0", "id": msg["id"], "error": {"code": e.code, "message": str(e)}})
            continue
        if "id" in msg and result is not None:
            send({"jsonrpc": "2.0", "id": msg["id"], "result": result})


if __name__ == "__main__":
    main()

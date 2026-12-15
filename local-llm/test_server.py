import json
import os
import subprocess
import sys
import tempfile
import unittest
import urllib.request
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import server  # noqa: E402

SERVER = os.path.join(HERE, "server.py")
BASE_URL = os.environ.get("LOCAL_LLM_BASE_URL", "http://127.0.0.1:9337/v1")


def mesh_reachable():
    try:
        urllib.request.urlopen(BASE_URL.rstrip("/") + "/models", timeout=3).read()
        return True
    except OSError:
        return False


class Client:
    def __init__(self, env=None):
        full_env = dict(os.environ)
        full_env.update(env or {})
        self.proc = subprocess.Popen(
            [sys.executable, "-I", SERVER],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env=full_env,
        )
        self.next_id = 1

    def send(self, method, params=None, notify=False):
        msg = {"jsonrpc": "2.0", "method": method}
        if params is not None:
            msg["params"] = params
        if not notify:
            msg["id"] = self.next_id
            self.next_id += 1
        self.proc.stdin.write(json.dumps(msg) + "\n")
        self.proc.stdin.flush()
        return None if notify else json.loads(self.proc.stdout.readline())

    def close(self):
        self.proc.stdin.close()
        self.proc.wait(timeout=10)
        self.proc.stdout.close()


class ServerTest(unittest.TestCase):
    def setUp(self):
        self.c = Client()
        self.addCleanup(self.c.close)
        r = self.c.send("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                       "clientInfo": {"name": "test", "version": "0"}})
        self.assertEqual(r["result"]["serverInfo"]["name"], "local-llm")
        self.c.send("notifications/initialized", notify=True)

    def test_tools_list(self):
        r = self.c.send("tools/list")
        names = {t["name"] for t in r["result"]["tools"]}
        self.assertEqual(names, {"ask_local", "list_local_models"})

    def test_ping_and_unknown_method(self):
        self.assertEqual(self.c.send("ping")["result"], {})
        self.assertEqual(self.c.send("nope/nothing")["error"]["code"], -32601)

    @unittest.skipUnless(mesh_reachable(), "mesh not reachable")
    def test_ask_local(self):
        r = self.c.send("tools/call", {"name": "ask_local", "arguments": {
            "prompt": "Reply with the single word: pong", "model": "qwen4", "max_tokens": 200}})
        self.assertFalse(r["result"].get("isError"), r)
        text = r["result"]["content"][0]["text"]
        self.assertIn("Qwen4-35B-A3B", text)
        self.assertIn("tokens", text)

    @unittest.skipUnless(mesh_reachable(), "mesh not reachable")
    def test_reasoning_model_answers_within_a_small_budget(self):
        r = self.c.send("tools/call", {"name": "ask_local", "arguments": {
            "prompt": "Translate to Spanish, reply with only the translation: The statusline is working.",
            "model": "qwen4", "max_tokens": 60}})
        self.assertFalse(r["result"].get("isError"), r)
        answer = r["result"]["content"][0]["text"].rsplit("\n\n[", 1)[0]
        self.assertIn("estado", answer.lower())

    @unittest.skipUnless(mesh_reachable(), "mesh not reachable")
    def test_budget_spent_on_reasoning_is_an_error_not_an_empty_answer(self):
        r = self.c.send("tools/call", {"name": "ask_local", "arguments": {
            "prompt": "Translate to Spanish: The statusline is working.",
            "model": "qwen4", "max_tokens": 20, "reasoning_effort": "high"}})
        self.assertTrue(r["result"].get("isError"), r)
        self.assertIn("reasoning", r["result"]["content"][0]["text"])

    @unittest.skipUnless(mesh_reachable(), "mesh not reachable")
    def test_list_and_unknown_model(self):
        r = self.c.send("tools/call", {"name": "list_local_models", "arguments": {}})
        self.assertIn("alias: qwen4, coder", r["result"]["content"][0]["text"])
        r = self.c.send("tools/call", {"name": "ask_local", "arguments": {
            "prompt": "hi", "model": "no-such-model", "max_tokens": 5}})
        self.assertTrue(r["result"]["isError"])
        self.assertIn("not served", r["result"]["content"][0]["text"])


QWEN4 = server.ALIASES["qwen4"]


class StubbedMesh:
    """Replaces server.http_json: serves the given model ids and records chat payloads."""

    def __init__(self, served):
        self.served = served
        self.chats = []
        self.bases = []
        self.answered_by = None

    def __call__(self, path, payload=None, base=server.BASE_URL):
        if path == "/models":
            return {"data": [{"id": m} for m in self.served]}
        self.chats.append(payload)
        self.bases.append(base)
        resp = {"choices": [{"message": {"content": "ok"}}],
                "usage": {"prompt_tokens": 7, "completion_tokens": 2}}
        if self.answered_by:
            resp["model"] = self.answered_by
        return resp


class AskLocalFilesTest(unittest.TestCase):
    def setUp(self):
        self.mesh = StubbedMesh([QWEN4])
        patcher = mock.patch.object(server, "http_json", self.mesh)
        patcher.start()
        self.addCleanup(patcher.stop)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)

    def write(self, name, content, mode="w"):
        path = os.path.join(self.tmp.name, name)
        with open(path, mode) as f:
            f.write(content)
        return path

    def test_files_are_appended_after_the_prompt_under_their_path(self):
        a = self.write("a.log", "alpha line\n")
        b = self.write("b.log", "beta line\n")
        text = server.ask_local({"prompt": "Summarize.", "files": [a, b]})
        content = self.mesh.chats[0]["messages"][-1]["content"]
        self.assertTrue(content.startswith("Summarize.\n\n"))
        self.assertIn(a + "\n```\nalpha line\n\n```", content)
        self.assertIn(b + "\n```\nbeta line\n\n```", content)
        self.assertLess(content.index(a), content.index(b))
        self.assertIn("21 file bytes sent", text)

    def test_no_files_leaves_the_prompt_untouched(self):
        text = server.ask_local({"prompt": "just this"})
        self.assertEqual(self.mesh.chats[0]["messages"][-1]["content"], "just this")
        self.assertNotIn("file bytes", text)

    def test_tilde_path_is_expanded(self):
        self.write("note.txt", "from home")
        with mock.patch.dict(os.environ, {"HOME": self.tmp.name}):
            server.ask_local({"prompt": "read", "files": ["~/note.txt"]})
        self.assertIn("from home", self.mesh.chats[0]["messages"][-1]["content"])

    def test_invalid_utf8_is_replaced_not_fatal(self):
        path = self.write("bin.txt", b"ok \xff\xfe end", mode="wb")
        server.ask_local({"prompt": "read", "files": [path]})
        content = self.mesh.chats[0]["messages"][-1]["content"]
        self.assertIn("ok �� end", content)

    def test_content_containing_a_fence_gets_a_longer_fence(self):
        path = self.write("md.md", "```py\nx = 1\n```\n")
        server.ask_local({"prompt": "read", "files": [path]})
        content = self.mesh.chats[0]["messages"][-1]["content"]
        self.assertIn(path + "\n````\n```py\nx = 1\n```\n\n````", content)

    def test_missing_file_names_the_file(self):
        missing = os.path.join(self.tmp.name, "nope.log")
        with self.assertRaises(server.ToolError) as cm:
            server.ask_local({"prompt": "read", "files": [missing]})
        self.assertIn(missing, str(cm.exception))
        self.assertEqual(self.mesh.chats, [])

    def test_directory_is_unreadable(self):
        with self.assertRaises(server.ToolError) as cm:
            server.ask_local({"prompt": "read", "files": [self.tmp.name]})
        self.assertIn(self.tmp.name, str(cm.exception))

    def test_relative_path_is_refused(self):
        with self.assertRaises(server.ToolError) as cm:
            server.ask_local({"prompt": "read", "files": ["rel/path.txt"]})
        self.assertIn("rel/path.txt", str(cm.exception))
        self.assertIn("absolute", str(cm.exception))

    def test_files_must_be_a_list_of_strings(self):
        for bad in ("a.txt", [1], [""]):
            with self.assertRaises(server.ToolError):
                server.ask_local({"prompt": "read", "files": bad})

    def test_file_over_400kb_is_refused_with_size_and_prefill_warning(self):
        big = self.write("big.log", "x" * (400 * 1024 + 1))
        with self.assertRaises(server.ToolError) as cm:
            server.ask_local({"prompt": "read", "files": [big]})
        msg = str(cm.exception)
        self.assertIn(big, msg)
        self.assertIn("409601 bytes", msg)
        self.assertIn("520 tok/s", msg)
        self.assertEqual(self.mesh.chats, [])

    def test_file_at_400kb_is_accepted(self):
        ok = self.write("ok.log", "x" * (400 * 1024))
        text = server.ask_local({"prompt": "read", "files": [ok]})
        self.assertIn("%d file bytes" % (400 * 1024), text)

    def test_total_over_1mb_is_refused(self):
        paths = [self.write("f%d.log" % i, "x" * (390 * 1024)) for i in range(3)]
        with self.assertRaises(server.ToolError) as cm:
            server.ask_local({"prompt": "read", "files": paths})
        msg = str(cm.exception)
        self.assertIn("total", msg)
        self.assertIn("1 MB", msg)
        self.assertIn("520 tok/s", msg)
        self.assertEqual(self.mesh.chats, [])

    def test_tool_schema_documents_files(self):
        ask = next(t for t in server.TOOLS if t["name"] == "ask_local")
        files = ask["inputSchema"]["properties"]["files"]
        self.assertEqual(files["type"], "array")
        self.assertEqual(files["items"], {"type": "string"})
        self.assertIn("files", ask["description"])


class AutoAliasTest(unittest.TestCase):
    def use_mesh(self, served):
        self.mesh = StubbedMesh(served)
        patcher = mock.patch.object(server, "http_json", self.mesh)
        patcher.start()
        self.addCleanup(patcher.stop)

    def test_auto_prefers_gpt_oss_when_served(self):
        self.use_mesh([QWEN4, "gpt-oss:20b"])
        server.ask_local({"prompt": "hi", "model": "auto"})
        self.assertEqual(self.mesh.chats[0]["model"], "gpt-oss:20b")

    def test_auto_lets_the_mesh_route_when_zeus_is_off(self):
        self.use_mesh([QWEN4, "mesh"])
        server.ask_local({"prompt": "hi", "model": "auto"})
        self.assertEqual(self.mesh.chats[0]["model"], "mesh")

    def test_footer_names_the_model_that_answered(self):
        self.use_mesh([QWEN4, "mesh"])
        self.mesh.answered_by = server.ALIASES["gemma"]
        text = server.ask_local({"prompt": "hi", "model": "auto"})
        self.assertIn("[" + server.ALIASES["gemma"] + " |", text)

    def test_auto_is_the_default_model(self):
        self.use_mesh([QWEN4, "gpt-oss:20b"])
        server.ask_local({"prompt": "hi"})
        self.assertEqual(self.mesh.chats[0]["model"], "gpt-oss:20b")
        ask = next(t for t in server.TOOLS if t["name"] == "ask_local")
        self.assertEqual(ask["inputSchema"]["properties"]["model"]["default"], "auto")

    def test_qwen4_stays_reachable_explicitly(self):
        self.use_mesh([QWEN4, "gpt-oss:20b"])
        server.ask_local({"prompt": "hi", "model": "qwen4"})
        self.assertEqual(self.mesh.chats[0]["model"], QWEN4)

    def test_auto_with_nothing_preferred_served_reports_not_served(self):
        def refuse(path, payload=None, base=server.BASE_URL):
            if path == "/models":
                return {"data": [{"id": "other-model"}]}
            raise server.ToolError("Mesh returned HTTP 404: no such model")

        with mock.patch.object(server, "http_json", refuse):
            with self.assertRaises(server.ToolError) as cm:
                server.ask_local({"prompt": "hi", "model": "auto"})
        self.assertIn("not served", str(cm.exception))
        self.assertIn("other-model", str(cm.exception))

    def test_list_local_models_shows_what_auto_resolves_to(self):
        self.use_mesh([QWEN4, "gpt-oss:20b"])
        self.assertIn("auto: currently gpt-oss:20b", server.list_local_models({}))
        self.use_mesh([QWEN4, "mesh"])
        self.assertIn("auto: currently mesh", server.list_local_models({}))

    def test_list_local_models_says_when_auto_has_nothing(self):
        self.use_mesh(["other-model"])
        self.assertIn("auto: no preferred model is served", server.list_local_models({}))


class PhoneTest(unittest.TestCase):
    def setUp(self):
        self.mesh = StubbedMesh([QWEN4])
        patcher = mock.patch.object(server, "http_json", self.mesh)
        patcher.start()
        self.addCleanup(patcher.stop)

    def test_phone_goes_to_the_phone_not_the_mesh(self):
        text = server.ask_local({"prompt": "hi", "model": "kane"})
        self.assertEqual(self.mesh.bases, [server.KANE_URL])
        self.assertIn(server.KANE_MODEL, text)

    def test_mesh_models_still_go_to_the_mesh(self):
        server.ask_local({"prompt": "hi", "model": "qwen4"})
        self.assertEqual(self.mesh.bases, [server.BASE_URL])

    def test_input_over_the_phone_context_is_refused_before_sending(self):
        with self.assertRaises(server.ToolError) as cm:
            server.ask_local({"prompt": "x" * (server.KANE_MAX_INPUT_CHARS + 1), "model": "kane"})
        self.assertIn("kane", str(cm.exception))
        self.assertEqual(self.mesh.chats, [])

    def test_phone_is_listed_as_a_model(self):
        ask = next(t for t in server.TOOLS if t["name"] == "ask_local")
        self.assertIn("kane", ask["description"])
        self.assertIn("kane", ask["inputSchema"]["properties"]["model"]["description"])


def phone_reachable():
    try:
        urllib.request.urlopen(server.KANE_URL.rsplit("/v1", 1)[0] + "/health", timeout=3).read()
        return True
    except OSError:
        return False


class LivePhoneTest(unittest.TestCase):
    @unittest.skipUnless(phone_reachable(), "phone not reachable")
    def test_phone_classifies(self):
        text = server.ask_local({"prompt": "Classify the sentiment of this review as positive or negative. "
                                           "Reply with one word.\n\nThe battery died after two days and support "
                                           "never answered.", "model": "kane", "max_tokens": 20})
        self.assertIn("negative", text.lower())
        self.assertIn(server.KANE_MODEL, text)


class UnreachablePhoneTest(unittest.TestCase):
    def test_clear_error_when_phone_down(self):
        c = Client(env={"LOCAL_LLM_KANE_URL": "http://127.0.0.1:1/v1"})
        self.addCleanup(c.close)
        c.send("initialize", {"protocolVersion": "2025-06-18"})
        r = c.send("tools/call", {"name": "ask_local", "arguments": {"prompt": "hi", "model": "kane"}})
        self.assertTrue(r["result"]["isError"])
        self.assertIn("kane", r["result"]["content"][0]["text"].lower())
        self.assertNotIn("ai-mode on", r["result"]["content"][0]["text"])


class UnreachableMeshTest(unittest.TestCase):
    def test_clear_error_when_mesh_down(self):
        c = Client(env={"LOCAL_LLM_BASE_URL": "http://127.0.0.1:1/v1"})
        self.addCleanup(c.close)
        c.send("initialize", {"protocolVersion": "2025-06-18"})
        r = c.send("tools/call", {"name": "ask_local", "arguments": {"prompt": "hi"}})
        self.assertTrue(r["result"]["isError"])
        self.assertIn("ai-mode on", r["result"]["content"][0]["text"])


if __name__ == "__main__":
    unittest.main()

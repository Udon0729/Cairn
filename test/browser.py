"""Run the browser suite on loopback with a disposable Firefox profile."""
import http.server
from pathlib import Path
import queue
import shutil
import subprocess
import tempfile
import threading


def run():
    messages = queue.Queue()

    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp) / "web"
        shutil.copytree("public", root / "public")
        checks = root / "test"
        checks.mkdir()
        shutil.copy("test/browser.js", checks)
        icons = Path(".local/assets/lucide-static/icons")
        if icons.is_dir():
            shutil.copytree(icons, checks / "icons")
        # Add a reporter only to this temporary copy. The same suite runs interactively.
        page = Path("test/browser.html").read_text()
        (checks / "browser.html").write_text(page.replace(
            '<script type="module" src="browser.js"></script>',
            """<script type="module">
            const report = document.querySelector('#report')
            try { await import('./browser.js') }
            catch (error) { report.textContent += error + '\\n' + error.stack }
            await fetch('/result', {method: 'POST', body: report.textContent})
            </script>"""))

        class Handler(http.server.SimpleHTTPRequestHandler):
            def __init__(self, *args, **kwargs):
                super().__init__(*args, directory=root, **kwargs)

            def log_message(self, *args):
                pass

            def do_POST(self):
                if self.path != "/result":
                    self.send_error(404)
                    return
                messages.put(self.rfile.read(int(self.headers["Content-Length"])).decode())
                self.send_response(204)
                self.end_headers()

        profile = Path(tmp) / "profile"
        profile.mkdir()
        with http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            url = f"http://127.0.0.1:{server.server_port}/test/browser.html"
            browser = subprocess.Popen(["firefox", "--headless", "--no-remote", "--profile", profile, url])
            try:
                result = messages.get(timeout=45)
                print(result)
                if not result.endswith("All checks passed"):
                    raise SystemExit("Browser checks failed")
            except queue.Empty:
                raise SystemExit("Firefox did not report a test result within 45 seconds")
            finally:
                browser.terminate()
                try:
                    browser.wait(timeout=8)
                except subprocess.TimeoutExpired:
                    browser.kill()
                    browser.wait()
                server.shutdown()


if __name__ == "__main__":
    run()

import json
import pathlib
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1] / "sdk"))
import papers


class ClientTest(unittest.TestCase):
    def test_mcp_command(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        home = pathlib.Path(tmp.name)
        directory = home / ".local/share/papers-lab/client"
        directory.mkdir(parents=True)
        (directory / "lab-hosts").write_text("lab-a\nlab-b\n")
        mock_home = patch.object(pathlib.Path, "home", return_value=home)
        mock_home.start()
        self.addCleanup(mock_home.stop)
        for host, extra in (("nixos", []), ("lab-a", ["--lab"]), ("lab-b.example.org", ["--lab"])):
            with patch.object(papers.socket, "gethostname", return_value=host), \
                    patch.dict(papers.os.environ, {"CAIRN_MCP": "/bin/cairn-mcp"}), \
                    patch.object(papers.subprocess, "check_output", return_value='{"result":{"content":[{"text":"{}"}]}}') as call:
                papers._call("studies")
                storage = "papers-lab" if extra else "papers"
                self.assertEqual(papers.Experiment("s", "t").directory, home / ".local/share" / storage / "runs/s/t")
                self.assertEqual(call.call_args.args[0], ["/bin/cairn-mcp", *extra])
                params = json.loads(call.call_args.kwargs["input"])["params"]
                self.assertEqual(params, {"name": "cairn_experiment_studies", "arguments": {}})


class NotebookTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.home = pathlib.Path(tmp.name)
        self.changes = []

        def send(action, data=None):
            if action == "studies":
                return {"studies": [{"study": "s", "metric": "WER"}]}
            self.changes.append(data)
            return {"rev": len(self.changes)}

        for p in (patch.object(papers, "_call", send), patch.object(pathlib.Path, "home", return_value=self.home)):
            p.start()
            self.addCleanup(p.stop)

    def new(self):
        return papers.Experiment("s", "r", code="v1", variant="baseline")

    def test_exploration_gate(self):
        for gate in ("proposal", "interpret"):
            with patch.object(papers, "_call", return_value={"studies": [{"study": "s", "gate": gate}]}):
                experiment = self.new()
                with self.assertRaises(RuntimeError):
                    with experiment:
                        self.fail("started without review")
                self.assertFalse(experiment.directory.exists())

    def test_complete(self):
        with self.new() as e:
            e.config(seed=7)
            e.log(WER=1.1, CER=2)
            e.log(WER=0)
            artifact = self.home / "figure.svg"
            artifact.write_text("test")
            e.artifact(artifact)
            e.finish(expected=3, actual=3, missing=0, exit_code=0, summary="All rows")
        self.assertEqual([r["base"] for r in self.changes], [0, 1])
        self.assertEqual(json.loads(e.result.read_text())["score"], 0)
        self.assertEqual(self.changes[-1]["artifacts"], ["figures/figure.svg"])
        self.assertEqual(self.changes[-1]["state"], "completed")
        with self.assertRaises(FileExistsError):
            with self.new():
                pass

    def test_provenance(self):
        with papers.Experiment("s", "r", code="v2", command="train --seed 7",
                               environment="lock:123", dataset_version="v3") as e:
            e.log(WER=1)
            e.finish(expected=1, actual=1, missing=0, exit_code=0, summary="Done")
        for record in (self.changes[0], json.loads((e.directory / "plan.json").read_text())):
            self.assertEqual(record["command"], "train --seed 7")
            self.assertEqual(record["environment"], "lock:123")
            self.assertEqual(record["datasetVersion"], "v3")

    def test_failure(self):
        with self.assertRaisesRegex(ValueError, "example"):
            with self.new() as e:
                e.start()
                raise ValueError("example")
        self.assertEqual(self.changes[-1]["state"], "failed")

    def test_missing(self):
        with self.assertWarns(UserWarning):
            with self.new() as e:
                e.log(WER=1)
                e.finish(expected=2, actual=1, missing=1, exit_code=0, summary="Partial")
        self.assertEqual(self.changes[-1]["state"], "unverified")

    def test_no_evidence(self):
        with self.assertWarns(UserWarning):
            with self.new() as e:
                e.log(WER=0)
        self.assertNotIn("exitCode", self.changes[-1])
        self.assertEqual(self.changes[-1]["state"], "unverified")


if __name__ == "__main__":
    unittest.main()

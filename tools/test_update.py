import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import update as u


def meta(num):
    return dict(image="ghcr.io/example/console@sha256:" + str(num)*64,
                revision=str(num)*40, version="v0.1." + str(num),
                config="sha256:" + str(num)*64,
                bridge=u.sha(bytes([num])))


class ReleaseSafety(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.addCleanup(os.chdir, Path.cwd())
        os.chdir(d.name)
        Path("bin").mkdir()
        self.old = meta(1)
        self.new = meta(2)
        u.save(u.active, self.old)
        u.save(u.journal, {"old": self.old, "next": self.new, "phase": "switch"})
        u.replace(u.binary, bytes([2]))
        u.replace(u.previous, bytes([1]))

    def test_repository_visibility(self):
        repo = "example/console"
        private = dict(private=True, id=123, full_name=repo)
        public = dict(private=False, id=123, full_name=repo)
        u.check_repository(private, repo, 123)
        u.check_repository(private, repo, 123, True)
        u.check_repository(public, repo, 123, True)
        for info, name, repo_id, allow in (
            (public, repo, 123, False),
            (public, repo, 123, "true"),
            (public, repo, 124, True),
            (public, "example/other", 123, True),
            (dict(public, private=None), repo, 123, True),
            (dict(public, id=True), repo, True, True),
        ):
            with self.assertRaises(ValueError):
                u.check_repository(info, name, repo_id, allow)

    def test_digest_required(self):
        for img in ["ghcr.io/example/console:latest", "ghcr.io/example/other@sha256:" + "a"*64]:
            with self.assertRaises(ValueError):
                u.pinned(dict(self.new, image=img), "example/console")

    def test_interrupted_switch(self):
        with patch.object(u, "start") as start, patch.object(u, "discard") as remove:
            u.recover("example/console")
            start.assert_called_once_with(self.old)
            remove.assert_called_once_with(self.new)
        self.assertEqual(u.binary.read_bytes(), bytes([1]))
        self.assertFalse(u.journal.exists())

    def test_committed_switch(self):
        u.save(u.active, self.new)
        with patch.object(u, "start") as start, patch.object(u, "discard") as remove:
            u.recover("example/console")
            start.assert_not_called()
            remove.assert_called_once_with(self.old)
        self.assertEqual(u.binary.read_bytes(), bytes([2]))
        self.assertFalse(u.previous.exists())


if __name__ == "__main__":
    unittest.main()

"""Exercise signed PR version commits and release tags against a disposable remote."""

import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

from version import next_version, release_intent


class VersionRules(unittest.TestCase):
    def test_release_intent_and_next_version(self):
        for branch, title, expected in [
            ("feature/diagram", "fix: title loses to branch", "v0.3.0"),
            ("feat/diagram", "", "v0.3.0"),
            ("codex/feat/diagram", "", "v0.3.0"),
            ("bug/zoom", "", "v0.2.1"),
            ("codex/fix/zoom", "", "v0.2.1"),
            ("hotfix/zoom", "", "v0.2.1"),
            ("v1.0", "", "v1.0.0"),
            ("codex/release/v1.0.0-beta.1", "", "v1.0.0-beta.1"),
            ("codex/v0.3-workbench", "feat(ui): workbench updates", "v0.3.0"),
            ("docs/contributing", "docs: update guide", None),
        ]:
            with self.subTest(branch=branch):
                intent = release_intent(branch, title)
                self.assertEqual(next_version("v0.2.0", intent) if intent else None, expected)

    def test_version_must_advance_in_semver_order(self):
        self.assertEqual(next_version("v0.2.0", ""), "v0.2.0")
        self.assertEqual(next_version("v1.0.0-rc.9", "v1.0.0-rc.10"), "v1.0.0-rc.10")
        self.assertEqual(next_version("v1.0.0-rc.10", "v1.0.0"), "v1.0.0")
        for target in ["v1.0.0", "v0.9.9", "v1.0.0-rc.1", "v1.1.0-beta.01", "v01.0.0"]:
            with self.subTest(target=target), self.assertRaises(ValueError):
                next_version("v1.0.0", target)


class SignedRelease(unittest.TestCase):
    def test_prepare_branch_and_tag_squash_commit(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.exercise(Path(tmp))

    def exercise(self, tmp):
        remote, work, keyring = [tmp / name for name in ("remote.git", "work", "keyring")]
        keyring.mkdir(mode=0o700)
        work.mkdir()
        env = {
            **os.environ, "GNUPGHOME": str(keyring), "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_AUTHOR_NAME": "SkyView test", "GIT_AUTHOR_EMAIL": "release@example.org",
            "GIT_COMMITTER_NAME": "SkyView test", "GIT_COMMITTER_EMAIL": "release@example.org",
        }

        def run(*args, check=True):
            result = subprocess.run(args, cwd=work, env=env, text=True, capture_output=True)
            if check and result.returncode:
                self.fail(f"{args[0]} {args[1]} failed: {result.stderr}")
            return result

        def git(*args):
            return run("git", *args).stdout.strip()

        def version_ref(*args, check=True):
            return run("bash", "deployment/release/version-ref.sh", *args, check=check)

        run("gpg", "--batch", "--pinentry-mode", "loopback", "--passphrase", "",
            "--quick-generate-key", "SkyView test <release@example.org>", "ed25519", "sign", "1d")
        keys = run("gpg", "--batch", "--with-colons", "--list-secret-keys").stdout
        env["SKYVIEW_RELEASE_FINGERPRINT"] = next(line.split(":")[9] for line in keys.splitlines()
                                                   if line.startswith("fpr:"))
        try:
            git("init", "--bare", "--initial-branch=main", str(remote))
            git("init", "--initial-branch=main")
            scripts = work / "deployment/release"
            scripts.mkdir(parents=True)
            for script in ("version-ref.sh", "version.py"):
                shutil.copyfile(Path(__file__).parent / script, scripts / script)
            (work / ".version").write_text("v0.2.0\n", encoding="ascii")
            git("add", ".")
            git("commit", "-m", "Existing main with missing v0.2.0 tag")
            baseline = git("rev-parse", "HEAD")
            git("remote", "add", "origin", str(remote))
            git("push", "origin", "main")
            branch = "feature/diagram"
            git("switch", "-c", branch)
            (work / "feature.txt").write_text("workbench\n", encoding="ascii")
            git("add", "feature.txt")
            git("commit", "-m", "Add workbench feature")
            proposed = git("rev-parse", "HEAD")
            git("push", "origin", branch)

            def remote_ref(ref):
                return git("-C", str(remote), "rev-parse", ref)

            self.assertNotEqual(version_ref("prepare", baseline, "minor", "main", check=False).returncode, 0)
            version_ref("prepare", proposed, "minor", branch)
            version_commit = remote_ref(branch)
            self.assertEqual(git("show", f"{version_commit}:.version"), "v0.3.0")
            self.assertEqual(git("diff", "--name-only", proposed, version_commit), ".version")
            git("verify-commit", version_commit)
            self.assertEqual(remote_ref("main"), baseline)
            self.assertEqual(git("rev-parse", "HEAD"), proposed, "the trusted checkout was never switched")
            self.assertEqual(git("ls-remote", "origin", "refs/tags/v0.3.0"), "")
            version_ref("prepare", proposed, "patch", branch)
            version_ref("prepare", version_commit, "minor", branch)
            self.assertEqual(remote_ref(branch), version_commit, "stale and repeat runs do not add commits")
            self.assertNotEqual(version_ref("tag", version_commit, "minor", check=False).returncode, 0)

            git("switch", "main")
            git("merge", "--squash", version_commit)
            git("commit", "-m", "feat: add workbench feature (#2)")
            merged = git("rev-parse", "HEAD")
            self.assertNotEqual(merged, version_commit)
            git("push", "origin", "main")
            self.assertNotEqual(version_ref("tag", merged, "patch", check=False).returncode, 0)
            hook = remote / "hooks/pre-receive"
            hook.write_text("#!/bin/sh\nwhile read -r old new ref; do\n"
                            '  if [ "$ref" = refs/tags/v0.3.0 ]; then exit 1; fi\n'
                            "done\n", encoding="ascii")
            hook.chmod(0o755)
            self.assertNotEqual(version_ref("tag", merged, "minor", check=False).returncode, 0)
            self.assertEqual(remote_ref("main"), merged)
            self.assertEqual(git("ls-remote", "origin", "refs/tags/v0.3.0"), "")
            hook.unlink()
            version_ref("tag", merged, "minor")
            version_ref("tag", merged, "minor")
            self.assertEqual(remote_ref("refs/tags/v0.3.0^{commit}"), merged)
            self.assertEqual(remote_ref("main"), merged)
            git("verify-tag", "v0.3.0")
        finally:
            run("gpgconf", "--kill", "gpg-agent")


if __name__ == "__main__":
    unittest.main()

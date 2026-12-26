"""Regression fixtures for the documentation and release checks. No network."""
import hashlib
import importlib.util
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import textwrap
import unittest

sys.dont_write_bytecode = True
from release_assets import asset_names, validate_directory, validate_remote

spec = importlib.util.spec_from_file_location("check_docs", Path(__file__).with_name("check-docs.py"))
docs = importlib.util.module_from_spec(spec)
spec.loader.exec_module(docs)


class ArtifactTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.folder = Path(tmp.name)
        self.tag = "v9.8.7-beta.2"

    def prepare(self, tag, beta, ipa):
        hashes = {}
        for name in asset_names(tag, beta, ipa) - {"checksums.txt"}:
            data = (tag + "\n" if name == "version.txt" else name).encode()
            (self.folder / name).write_bytes(data)
            hashes[name] = hashlib.sha256(data).hexdigest()
        (self.folder / "checksums.txt").write_text("".join(f"{h}  {name}\n" for name, h in hashes.items()))

    def test_artifacts(self):
        for beta, ipa, count in [(False, False, 8), (True, False, 9), (True, True, 10)]:
            with self.subTest(beta=beta, ipa=ipa):
                tag = self.tag if beta else "v9.8.7"
                self.prepare(tag, beta, ipa)
                hashes = validate_directory(self.folder, tag, beta, ipa)
                self.assertEqual(len(hashes), count)
                data = dict(draft=False, prerelease=beta, tag_name="beta" if beta else tag,
                            assets=[dict(name=n, size=1, state="uploaded", digest="sha256:" + h)
                                    for n, h in hashes.items()])
                validate_remote(data, tag, beta, ipa, hashes)
                data["assets"][0]["state"] = "starter"
                with self.assertRaisesRegex(ValueError, "incomplete upload"):
                    validate_remote(data, tag, beta, ipa, hashes)
                data["assets"][0].update(state="uploaded", digest="sha256:wrong")
                with self.assertRaisesRegex(ValueError, "digest differs"):
                    validate_remote(data, tag, beta, ipa, hashes)
                with self.assertRaises(ValueError):
                    validate_directory(self.folder, tag, beta, not ipa)
                for item in self.folder.iterdir():
                    item.unlink()

    def test_stale_assets_and_version(self):
        self.prepare(self.tag, True, False)
        old = self.folder / "Multigravity-v9.8.7-beta.1-unsigned.ipa"
        old.write_bytes(b"old")
        with self.assertRaisesRegex(ValueError, "unexpected"):
            validate_directory(self.folder, self.tag, True, False)
        old.unlink()
        (self.folder / "version.txt").write_text("v9.8.7-beta.1\n")
        with self.assertRaisesRegex(ValueError, "version.txt"):
            validate_directory(self.folder, self.tag, True, False)

    def test_corrupt_archive(self):
        self.prepare(self.tag, True, False)
        (self.folder / "multigravity-linux-arm64.tar.gz").write_bytes(b"wrong")
        with self.assertRaisesRegex(ValueError, "checksum mismatch"):
            validate_directory(self.folder, self.tag, True, False)


class DocumentationTests(unittest.TestCase):
    def setUp(self):
        docs.ERRORS.clear()

    def test_channel_and_uninstall_examples(self):
        for line in ("MGY_CHANNEL=beta curl https://example.invalid | bash",
                     "MGY_LANG=en curl https://example.invalid | bash",
                     "curl https://example.invalid/uninstall.sh | bash",
                     "winget install GHSaiMo.Multigravity", "E2EE v2"):
            with self.subTest(line=line):
                docs.ERRORS.clear()
                docs.common("example", line)
                self.assertTrue(docs.ERRORS)

    def test_ipa_must_be_conditional(self):
        docs.check_ipa("example", "Get `*-unsigned.ipa` from Beta Assets. No APNs.", "en")
        self.assertTrue(docs.ERRORS)

    def test_turkish_anchor(self):
        self.assertEqual(docs.slug("İleri Düzey"), "i\u0307leri-düzey")

    def test_markdown_resources(self):
        docs.links("README.md", '[missing](docs/missing_file.md) [gone](#gone)')
        self.assertEqual(len(docs.ERRORS), 2)

    def test_encoded_parent_is_outside_the_repository(self):
        docs.links("README.md", "[outside](%2e%2e/example.md#heading)", headings=True)
        self.assertEqual(len(docs.ERRORS), 1)
        self.assertIn("outside repository", docs.ERRORS[0])

    def test_render_rolling_release_notes(self):
        # Exercise only the note-rendering step. No tag, checkout, upload or credentials.
        workflow = docs.read(".github/workflows/release.yml")
        step = workflow.split("- name: Prepare Release Notes\n", 1)[1].split("\n      - ", 1)[0]
        script = textwrap.dedent(step.split("run: |\n", 1)[1])
        tag = "v9.8.7-beta.2"
        for ipa in (False, True):
            with self.subTest(ipa=ipa), tempfile.TemporaryDirectory() as home:
                env = dict(HOME=home, PATH=os.defpath, VERSION_TAG=tag, IS_PRERELEASE="true",
                           GITHUB_OUTPUT=str(Path(home) / "outputs"), BUILD_IOS_IPA=str(ipa).lower())
                subprocess.run(["bash", "-s"], cwd=home, env=env, input=script, text=True,
                               check=True, timeout=10)
                notes = (Path(home) / "release-meta/prerelease_body.md").read_text(encoding="utf-8")
                self.assertEqual(notes.count(".ipa"), 2 if ipa else 0)
                self.assertEqual(notes.count("Multigravity-" + tag + "-unsigned.ipa"), 2 if ipa else 0)
                self.assertEqual(notes.count(docs.FACTS["testflight"]), 2)
                self.assertIn(docs.INSTALL + " -s -- --beta", notes)
                self.assertEqual(notes.count("Multigravity-" + tag + ".apk"), 2)


if __name__ == "__main__":
    unittest.main()

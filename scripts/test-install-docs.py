"""Exercise the install examples offline. Never fetch, install, or uninstall."""
import os
from pathlib import Path
import re
import shlex
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
SCRIPT = (ROOT / "scripts/install.sh").read_text(encoding="utf-8")
PREFIX, MARKER, _ = SCRIPT.partition("\n# Download source preference:")
URL = "https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh"


class ExampleTests(unittest.TestCase):
    def parse(self, args, **env):
        self.assertTrue(MARKER, "Update the parser boundary before running this test")
        self.assertNotRegex(PREFIX, r"(?m)^\s*(?:mkdir|curl|wget|sudo|install)\b")
        probe = PREFIX + '\nprintf "%s %s %s\\n" "$UI_LANG" "$INSTALL_CHANNEL" "$RELEASE_PAGE_URL"\n'
        with tempfile.TemporaryDirectory() as home:
            return subprocess.check_output(
                ["bash", "-s", "--", *args],
                input=probe, text=True, cwd=home, timeout=10,
                env={"HOME": home, "PATH": os.defpath, "LANG": "en_US.UTF-8", **env},
            ).strip().split()

    def test_install_examples(self):
        examples = re.findall(r"^#\s+curl -fsSL " + re.escape(URL) + r" \| (bash.*)$", SCRIPT, re.M)
        expected = {
            "bash": ("en", "stable"),
            "bash -s -- --lang en": ("en", "stable"),
            "bash -s -- --beta": ("en", "beta"),
            "bash -s -- --lang ja --beta": ("ja", "beta"),
        }
        self.assertCountEqual(examples, expected.keys())
        for example in examples:
            with self.subTest(example=example):
                lang, channel = expected[example]
                page = "tag/beta" if channel == "beta" else "latest"
                self.assertEqual(self.parse(shlex.split(example)[3:]), [
                    lang, channel, "https://github.com/GHSaiMo/antigravity-mobile/releases/" + page,
                ])

    def test_explicit_flags_win_over_environment(self):
        self.assertEqual(self.parse(["--lang", "en", "--beta"], MGY_LANG="zh", MGY_CHANNEL="stable")[:2],
                         ["en", "beta"])
        self.assertEqual(self.parse(["--channel", "stable"], MGY_CHANNEL="beta")[1], "stable")


if __name__ == "__main__":
    unittest.main()

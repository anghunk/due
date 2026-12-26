"""Prepare the release metadata in the disposable Actions checkout."""
import json
import os
from pathlib import Path
import re
import subprocess


def version_tuple(value):
    if not re.fullmatch(r"(0|[1-9][0-9]{0,4})(\.(0|[1-9][0-9]?)){2}", value):
        raise ValueError(f"Invalid stable version: {value}")
    return tuple(map(int, value.split(".")))


def prepare():
    config = json.loads(Path("mygo.json").read_text())
    version = config["version"]
    current = version_tuple(version)
    # MyGo maps both 0.0.0 and 0.0.1 to Android versionCode 1.
    if current == (0, 0, 0) or "versionCode" in config["android"]:
        raise ValueError("Use version >= 0.0.1 and let MyGo derive versionCode")
    previous = os.environ.get("PREVIOUS_TAG", "")
    if previous and current <= version_tuple(previous.removeprefix("v")):
        print("Version already published or older, skipping")
        return
    tag = "v" + version
    notes = Path("CHANGELOG.md").read_text()
    sections = re.split(r"^## ([0-9.]+)[ \t]*$", notes, flags=re.M)
    body = dict(zip(sections[1::2], sections[2::2])).get(version, "").strip()
    if not body:
        span = previous + "..HEAD" if previous else "HEAD"
        body = subprocess.check_output(
            ["git", "log", "--no-merges", "-20", "--format=- %s", span], text=True
        ).strip() or "更新到 " + tag
    Path("android/repository.txt").write_text(os.environ["GITHUB_REPOSITORY"] + "\n")
    Path(os.environ["RUNNER_TEMP"], "notes.md").write_text(body + "\n")
    with open(os.environ["GITHUB_OUTPUT"], "a") as out:
        print(f"tag={tag}\nversion={version}", file=out)


if __name__ == "__main__":
    prepare()

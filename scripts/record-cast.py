#!/usr/bin/env python3
"""Synthesise docs/assets/demo.cast by driving skillscope via tmux.

Captures the pane state after each scripted keystroke and emits an asciinema
v2 cast (https://docs.asciinema.org/manual/asciicast/v2/). Run from the repo
root via `make demo-cast`. The binary at ./bin/skillscope must already be
built.
"""

import json
import os
import subprocess
import sys
import time
from pathlib import Path

WIDTH, HEIGHT = 110, 32
SESSION = "ssc_cast"

repo = Path(__file__).resolve().parent.parent
binary = repo / "bin" / "skillscope"
if not binary.exists():
    sys.exit(f"binary not found: {binary} (run `make build` first)")

cmd = (
    f"{binary} -demo-home {repo / 'testdata' / 'home'} "
    f"-demo-repo {repo / 'testdata' / 'project'}"
)

subprocess.run(["tmux", "kill-session", "-t", SESSION], stderr=subprocess.DEVNULL)
subprocess.run(
    ["tmux", "new-session", "-d", "-s", SESSION, "-x", str(WIDTH), "-y", str(HEIGHT), cmd],
    check=True,
)
time.sleep(1.5)

# (delay_before_capture_in_seconds, keys_to_send_or_None)
script = [
    (0.0, None),       # initial matrix frame
    (1.5, ["2"]),      # switch to tree
    (1.2, ["3"]),      # switch to diff
    (1.5, ["1"]),      # back to matrix
    (1.2, ["space"]),  # open modal preview
    (1.5, ["j"] * 5),  # scroll preview down
    (1.0, ["escape"]),
    (0.8, ["/"]),
    (0.6, list("git")),
    (0.8, ["enter"]),
    (1.2, None),
]


def capture() -> str:
    r = subprocess.run(
        ["tmux", "capture-pane", "-t", SESSION, "-p", "-e"],
        capture_output=True,
        text=True,
    )
    return r.stdout


def send(keys):
    if keys is None:
        return
    for k in keys:
        subprocess.run(["tmux", "send-keys", "-t", SESSION, k])
        time.sleep(0.05)


frames = []
t = 0.0
prev = ""
for delay, keys in script:
    if keys:
        send(keys)
    time.sleep(delay)
    cur = capture()
    if cur != prev:
        payload = "\x1b[H\x1b[2J\x1b[3J" + cur
        frames.append([t, "o", payload])
        prev = cur
    t += delay

subprocess.run(["tmux", "send-keys", "-t", SESSION, "q"])
time.sleep(0.5)
subprocess.run(["tmux", "kill-session", "-t", SESSION], stderr=subprocess.DEVNULL)

header = {
    "version": 2,
    "width": WIDTH,
    "height": HEIGHT,
    "timestamp": int(time.time()),
    "title": "skillscope demo",
    "env": {"TERM": "xterm-256color", "SHELL": "/bin/bash"},
}
out_path = repo / "docs" / "assets" / "demo.cast"
out_path.parent.mkdir(parents=True, exist_ok=True)
with open(out_path, "w") as f:
    f.write(json.dumps(header) + "\n")
    for fr in frames:
        f.write(json.dumps(fr) + "\n")
print(f"wrote {out_path} with {len(frames)} frames over {t:.1f}s")

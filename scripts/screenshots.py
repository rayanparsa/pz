#!/usr/bin/env python3
"""Draw the terminal images of the README: docs/assets/*.svg.

Every image is the real output of pz. Each scene runs in its own zsh on a
pseudo-terminal, with a temporary HOME, so nothing of yours is read or shown.

Usage: make screenshots   (needs zsh and Python 3, no packages)
"""

import html
import os
import pty
import re
import select
import shutil
import subprocess
import sys
import tempfile
import time
import unicodedata
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "docs" / "assets"

FILES = {
    ".pz/config.yaml": """\
version: 1
profiles:
  work: {default: true, description: Work AWS account and cluster}
  acme: {description: ACME client, dirs: [~/src/acme]}
  aws-prod: {description: "Production, read only"}
  personal: {description: Personal projects}
""",
    ".pz/profiles/work.sh": """\
export AWS_PROFILE=work
export KUBECONFIG="$HOME/.kube/work"
export OPENAI_API_KEY=sk-proj-example-only
export PATH="$HOME/work/bin:$PATH"
alias k=kubectl
""",
    ".pz/profiles/acme.sh": "export AWS_PROFILE=acme\nexport KUBECONFIG=\"$HOME/.kube/acme\"\n",
    ".pz/profiles/aws-prod.sh": "export AWS_PROFILE=prod-readonly\nexport AWS_REGION=eu-west-1\n",
    ".pz/profiles/personal.sh": "export AWS_PROFILE=personal\n",
    "src/acme/README.md": "",
    "src/shop/.env": "DATABASE_URL=postgres://localhost/shop\nPORT=3000\n",
}

# name: (title, commands run first without being shown, commands shown)
# The shell is interactive, so it starts with the default profile, work.
SCENES = {
    "pz": ("pz", ["pz off"], ["pz work", "pz status", "pz off"]),
    "stack": ("stacking", [], ["pz add aws-prod", "pz off work", "pz current"]),
    "folders": ("folders", [], ["cd ~/src/acme", "cd ~"]),
    "env": (".env files", [], ["cd ~/src/shop", "pz allow", "cd ~"]),
    "picker": ("pz use", ["pz off"], ["pz use"]),
    "ls": ("pz ls", [], ["pz ls"]),
    "help": ("pz", [], ["pz"]),
}

BG, FG, BORDER = "#0d1117", "#e6edf3", "#30363d"
COLORS = {31: "#ff7b72", 32: "#3fb950", 33: "#d29922", 34: "#58a6ff", 36: "#39c5cf"}
CHAR, LINE, PAD, TOP = 8.43, 20, 20, 71


def write_home(home):
    for name, text in FILES.items():
        path = home / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)


def run(pz_dir, setup, commands):
    """Return what a terminal shows for the commands, with its colors."""
    home = Path(tempfile.mkdtemp(prefix="pz-", dir="/tmp")).resolve()
    try:
        write_home(home)
        script = ['eval "$(pz init zsh)"', "stty -echo"]
        script += [f"{{ {c}; }} >/dev/null 2>&1" for c in setup]
        script.append("print -r -- @@start")
        for i, c in enumerate(commands):
            if i:
                script.append("print")
            script.append(f"print -r -- $'\\e[32m❯\\e[0m \\e[1m{c}\\e[0m'")
            script.append(c)
        script.append("print -r -- @@end")
        (home / "scene.zsh").write_text("\n".join(script) + "\n")
        env = {
            "HOME": str(home), "PATH": f"{pz_dir}:/usr/bin:/bin", "TERM": "xterm-256color",
            "LANG": "en_US.UTF-8", "SHELL": "/bin/zsh",
        }
        pid, fd = pty.fork()
        if pid == 0:
            os.chdir(home)
            os.execvpe("zsh", ["zsh", "-f", "-i", str(home / "scene.zsh")], env)
        data, deadline = b"", time.time() + 20
        while b"@@end" not in data and b"esc cancel" not in data:
            if time.time() > deadline:
                sys.exit(f"timeout in {commands}: {data!r}")
            if select.select([fd], [], [], 0.2)[0]:
                try:
                    chunk = os.read(fd, 65536)
                except OSError:
                    break
                if not chunk:
                    break
                data += chunk
        os.close(fd)  # hangs up a waiting picker
        os.waitpid(pid, 0)
    finally:
        shutil.rmtree(home, ignore_errors=True)
    text = data.decode().replace("\r", "").replace(str(home), "/Users/me")
    if "@@start\n" not in text:
        sys.exit(f"{commands} did not start: {text}")
    text = text.split("@@start\n", 1)[1].split("@@end", 1)[0]
    text = re.sub(r"\x1b\[[?0-9;]*[A-Zac-ln-z]", "", text)
    return re.sub(r"\n{3,}", "\n\n", text).strip("\n").split("\n")


def width(s):
    return sum(2 if unicodedata.east_asian_width(c) in "WF" else 1 for c in s)


def draw(title, lines):
    rows, longest = [], 0
    for n, line in enumerate(lines):
        col, style, spans = 0, {}, []
        for part in re.split(r"(\x1b\[[0-9;]*m)", line):
            code = re.fullmatch(r"\x1b\[([0-9;]*)m", part)
            if code:
                for c in (int(x or 0) for x in code[1].split(";")):
                    if c == 0:
                        style = {}
                    elif c == 1:
                        style["font-weight"] = "700"
                    elif c == 2:
                        style["fill-opacity"] = "0.55"
                    elif c in COLORS:
                        style["fill"] = COLORS[c]
                    else:
                        sys.exit(f"unknown color code {c}")
            elif part:
                attrs = "".join(f' {k}="{v}"' for k, v in style.items())
                spans.append(f'<tspan x="{PAD + col * CHAR:.1f}"{attrs}>{html.escape(part)}</tspan>')
                col += width(part)
        longest = max(longest, col)
        if spans:
            rows.append(f'<text y="{TOP + n * LINE}" xml:space="preserve">{"".join(spans)}</text>')
    w = max(round(2 * PAD + longest * CHAR), 480)
    h = TOP + len(lines) * LINE + 5
    name = html.escape(title)
    return "\n".join([
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" role="img" aria-label="{name}">',
        f"<title>{name}</title>",
        f'<rect x="0.5" y="0.5" width="{w - 1}" height="{h - 1}" rx="10" fill="{BG}" stroke="{BORDER}"/>',
        '<circle cx="26" cy="18" r="6" fill="#ff5f57"/>',
        '<circle cx="46" cy="18" r="6" fill="#febc2e"/>',
        '<circle cx="66" cy="18" r="6" fill="#28c840"/>',
        f'<text x="{w // 2}" y="23" text-anchor="middle" fill="{FG}" fill-opacity="0.5" font-family="-apple-system, BlinkMacSystemFont, Segoe UI, sans-serif" font-size="13">{name}</text>',
        f'<g font-family="SF Mono, Menlo, Monaco, Consolas, DejaVu Sans Mono, monospace" font-size="14" fill="{FG}">',
        *rows,
        "</g></svg>",
        "",
    ])


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as bin_dir:
        subprocess.run([
            "go", "build", "-ldflags", "-X github.com/rayanparsa/pz/internal/cli.Version=dev",
            "-o", f"{bin_dir}/pz", "./cmd/pz",
        ], cwd=ROOT, check=True)
        for name, (title, setup, commands) in SCENES.items():
            lines = run(bin_dir, setup, commands)
            (OUT / f"{name}.svg").write_text(draw(title, lines))
            print(f"docs/assets/{name}.svg")
            if "-v" in sys.argv:
                print("\n".join(lines) + "\n")


if __name__ == "__main__":
    main()

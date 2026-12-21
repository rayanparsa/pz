<div align="center">

# pz

**Switch shell profiles in place, and get a clean shell back.**

One small file per context: variables, aliases and functions.<br>
`pz work` loads it into this terminal, `pz off` puts everything back.

[![ci](https://github.com/rayanparsa/pz/actions/workflows/ci.yml/badge.svg)](https://github.com/rayanparsa/pz/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Platform: macOS and Linux](https://img.shields.io/badge/platform-macOS%20%7C%20Linux-lightgrey.svg)

[Install](#install) · [Quick start](#quick-start) · [Folders](#folders) · [.env files](#env-files) · [Config](#config) · [Commands](#commands)

</div>

```console
$ pz work
  ✓ work  +3 vars · ~1 var · 1 alias
$ pz status
  ● work  ~/.pz/profiles/work.sh
    + AWS_PROFILE=work
    + KUBECONFIG=/Users/me/.kube/work
    + OPENAI_API_KEY=sk-proj****
    ~ PATH  +/Users/me/work/bin
    aliases   k
$ cd ~/src/acme
  ✓ ~/src/acme/.env  +2 vars
$ pz off
  ✓ work  unloaded
```

## Features

|                      |                                                                                                                                       |
|----------------------|---------------------------------------------------------------------------------------------------------------------------------------|
| **Plain scripts**    | A profile is a shell file that gets sourced. There is nothing to learn and no cleanup code to write.                                   |
| **Clean unload**     | Variables, aliases and functions go back to what they were, also ones that existed before. `PATH` is restored entry by entry.          |
| **Stacking**         | Load several profiles and unload them in any order. A `shared` profile can sit under all of them.                                      |
| **Folders**          | `cd` into a project and its profile loads. Leave, and the one you had before is back.                                                  |
| **Safe `.env`**      | Loaded on `cd`, only after you allow the file. It is read as data, never run, and can not set keys like `PATH` or `DYLD_*`.            |
| **Per terminal**     | Other terminals never change. Child shells and tmux panes start with the same profiles.                                                |
| **Git sync**         | `pz link`, `pz push` and `pz pull` keep your profiles in a private repo.                                                               |

## Install

```bash
go install github.com/rayanparsa/pz/cmd/pz@latest
```

Add one line to your rc file, then open a new terminal:

```bash
eval "$(pz init zsh)"     # ~/.zshrc, after compinit if you use it
eval "$(pz init bash)"    # ~/.bashrc (on macOS, ~/.bash_profile must source it)
```

pz works in zsh and bash (3.2 and newer) on macOS and Linux.

## Quick start

```bash
pz new work        # create ~/.pz/profiles/work.sh and open it in your editor
pz work            # load it (the same as pz use work)
pz status          # see what it changed
pz add aws-prod    # stack another one on top
pz off             # put everything back
```

## Profiles

A profile is a file in `~/.pz/profiles`. Its name is the file name: `work.sh`,
or `work.zsh` and `work.bash` for one shell only.

```bash
# ~/.pz/profiles/work.sh
export AWS_PROFILE=work
export KUBECONFIG="$HOME/.kube/work"
export PATH="$HOME/work/bin:$PATH"
alias k=kubectl
deploy() { ./scripts/deploy.sh --env work "$@"; }

# Optional: undo what pz can not see (files, shell options, agents).
pz_unload() {
  ssh-agent -k >/dev/null
}
```

- Use `export`. Only exported variables are tracked, and `local`, `declare` and `typeset` without `-g` disappear after
  loading, because the file is sourced inside a function.
- What you change yourself after loading stays. pz leaves it alone and tells you.
- Lists (`*PATH` and `*_DIRS`) are restored entry by entry, so what nvm or pyenv added since stays.
- pz can not see shell options, unexported variables or commands the profile ran. Undo those in `pz_unload`.

**Child shells** (a new tmux pane, `zsh` in zsh) inherit variables but not aliases and functions, so pz sources the same
profiles again there, with `PZ_RELOAD=1`. Guard what should run once:

```bash
if [[ -z "${PZ_RELOAD-}" ]]; then aws sso login --profile work; fi
```

## Folders

Give a profile `dirs` in `~/.pz/config.yaml`, and it loads when you `cd` into one of them:

```yaml
profiles:
  acme:
    dirs: [~/work/acme]
```

- The longest matching folder wins. Subfolders count too.
- **What you choose yourself wins.** After `pz use dev`, folders do not switch profiles until `pz off`.
- After `pz off` in a claimed folder, it stays off until you enter the folder again.
- Leaving brings back what was loaded before. Change that with `settings.on_leave`: `restore`, `default` or `keep`.

## .env files

pz loads the nearest `.env` in this folder or a parent, and unloads it when you leave.

A `.env` often comes with a repo you just cloned, so pz asks first:

```console
$ cd ~/src/new-repo
  › ~/src/new-repo/.env is not loaded: you have not allowed it yet
  next  pz allow
$ pz allow
  ✓ allowed ~/src/new-repo/.env
  ✓ ~/src/new-repo/.env  +4 vars
```

- pz asks again when the file changes. `pz deny` takes the approval back.
- Folders under `settings.trusted_dirs` need no approval.
- Files are `KEY=value` lines with `export`, quotes, comments and `$VAR`. Commands in them are never run.
- `PATH`, `HOME`, `LD_*`, `DYLD_*`, `BASH_ENV`, `PROMPT_COMMAND` and similar keys are always ignored, with a warning.
  Other tools read other variables (`NODE_OPTIONS`, `GIT_SSH_COMMAND`), so look at a file before you allow it.

By default this works in every folder. A `dotenvs` section replaces that with your own rules:

| Key       | Default  | Meaning                                                                                                          |
|-----------|----------|------------------------------------------------------------------------------------------------------------------|
| `dirs`    |          | Folders the rule is for. The longest match wins. One rule can leave it out: it covers all other folders.          |
| `files`   | `[.env]` | File names to load. Later ones win.                                                                              |
| `scope`   | `tree`   | `tree` keeps the file loaded in subfolders, `dir` only in its own folder.                                        |
| `enabled` | `true`   | `false` means: never load a `.env` in these folders.                                                             |

`dotenvs: {}` turns `.env` loading off.

## Config

`~/.pz/config.yaml` is optional: without it, every file in `profiles/` is a profile. `pz config edit` creates and checks
it. See [examples/config.yaml](examples/config.yaml) for every key.

| Setting          | Default               | Meaning                                                                                                              |
|------------------|-----------------------|----------------------------------------------------------------------------------------------------------------------|
| `startup`        | `default`             | New terminals outside a claimed folder: load the `default` profile, `prompt` for one, show a `notice`, or `none`.    |
| `prompt_timeout` | `0`                   | Seconds before `prompt` gives up. 0 waits.                                                                           |
| `on_leave`       | `restore`             | Leaving a claimed folder: `restore`, `default` or `keep`.                                                            |
| `trusted_dirs`   |                       | Folders whose `.env` files need no `pz allow`.                                                                       |
| `quiet`          | `false`               | Hide the `✓` lines.                                                                                                  |
| `prompt.mode`    | `env`                 | `ps1` puts the profile in front of your prompt. With `env`, use `$PZ_PROFILE` in starship or powerlevel10k.          |
| `prompt.format`  | `"[{label}] "`        | Text for `ps1` mode. `{label}` and `{name}` are replaced.                                                            |
| `profiles_dir`   | `~/.pz/profiles`      | Where the profile files are.                                                                                         |

| Profile key   | Meaning                                                                  |
|---------------|--------------------------------------------------------------------------|
| `default`     | Load it in new terminals. One profile only.                              |
| `shared`      | Load it under every other profile. One profile only.                     |
| `dirs`        | Folders that load it.                                                    |
| `description` | Shown in `pz ls`, the picker and tab completion.                         |
| `label`       | Shorter name for the prompt.                                             |
| `file`        | File name in `profiles_dir`, when it is not the profile's name.          |
| `enabled`     | `false` hides the profile and blocks loading it.                         |

Where no one can answer (no terminal, or VS Code reading your shell's variables), `prompt` acts like `default`.

## Sync with git

```bash
pz link git@github.com:you/my-profiles.git   # first machine: commits and pushes ~/.pz
pz link git@github.com:you/my-profiles.git   # another machine: checks it out
pz push                                      # commit and push changes
pz pull                                      # get them, and see what to reload
```

> [!WARNING]
> Profiles often hold secrets. Use a **private** repo.

Profiles named `<name>.local` and your `.env` approvals stay on the machine.

## Commands

`pz` on its own shows the menu, and `pz <command> --help` the details.

| Command                                 | What it does                                                          |
|-----------------------------------------|-----------------------------------------------------------------------|
| `pz use [profile...]`, `pz <profile>`   | Switch to a profile, or pick one. `--no-shared` skips the shared one. |
| `pz add <profile...>`                   | Load on top of the loaded ones.                                       |
| `pz off [profile...]`                   | Unload, everything by default.                                        |
| `pz reload [profile...]`                | Load again after editing.                                             |
| `pz exec <profile...> -- <command>`     | Run one command with a profile. This shell does not change.           |
| `pz status`, `pz current`               | What is loaded and what it changed; only the names.                   |
| `pz ls`, `pz show`, `pz path`           | List profiles, print one, print its path.                             |
| `pz diff <profile>`                     | Preview which variables it would change.                              |
| `pz new`, `edit`, `cp`, `mv`, `rm`      | Manage profile files.                                                 |
| `pz allow`, `pz deny`                   | Approve this folder's `.env`, or take that back.                      |
| `pz config edit`, `check`, `path`       | The config file.                                                      |
| `pz link`, `push`, `pull`, `git`        | Sync `~/.pz` with a git repo.                                         |

`ls`, `status`, `current` and `config check` take `--json`. Exit codes: `0` success, `1` failed, `64` bad command line;
`pz exec` and `pz git` pass on the code of the command. `NO_COLOR` turns colors off.

| Variable                 | Meaning                                                |
|--------------------------|--------------------------------------------------------|
| `PZ_HOME`                | The pz folder, instead of `~/.pz`.                     |
| `PZ_DISABLE`             | Set it to skip pz when a shell starts.                 |
| `PZ_PROFILE`, `PZ_LABEL` | The loaded profiles, for prompts. Stacked: `work+aws`. |
| `PZ_RELOAD`              | Set while a child shell loads a profile again.         |

## Known limitations

- If two stacked profiles set a variable to the *same* value, unloading the lower one takes that value away.
- Profiles are not loaded in shells without the integration, such as scripts. Use `pz exec` there.
- PowerShell and Windows are not supported yet.

## Development

```bash
make test          # unit tests
make -j2 e2e       # real bash and zsh sessions with their own HOME
make lint          # golangci-lint
```

## License

[MIT](LICENSE)

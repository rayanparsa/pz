<div align="center">

# pz

**Switch shell profiles in place, and get a clean shell back.**

One small file per context: variables, aliases and functions.<br>
`pz work` loads it into this terminal, `pz off` puts everything back.

[![ci](https://github.com/rayanparsa/pz/actions/workflows/ci.yml/badge.svg)](https://github.com/rayanparsa/pz/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Platform: macOS and Linux](https://img.shields.io/badge/platform-macOS%20%7C%20Linux-lightgrey.svg)

[Why](#why) · [Install](#install) · [Quick start](#quick-start) · [Documentation](docs/README.md)

<img src="docs/assets/pz.svg" alt="pz work loads a profile, pz status lists the variables, PATH entry and alias it changed with the API key masked, and pz off unloads it" width="480">

</div>

## What is pz?

pz is a small command line tool that switches your terminal between contexts: work, a client, a personal project.
Each context is a **profile**, a plain shell file with the variables, aliases and functions it needs.

Loading a profile changes the shell you are in. There is no subshell and no new window, and your history stays. pz
records what the file changed, so unloading it brings back what was there before.

## Why?

You work for more than one client or account, and each needs its own `AWS_PROFILE`, `KUBECONFIG`, API keys and
shortcuts. The usual ways each leave a gap:

| Instead of pz                           | What goes wrong                                                                                       |
|-----------------------------------------|-------------------------------------------------------------------------------------------------------|
| Everything in `.zshrc`                  | Every terminal has every key, and only one account can be the default.                                |
| `source work.sh`                        | Nothing undoes it. Old values stay behind, and a command can reach the wrong account.                 |
| A subshell per context                  | Contexts nest, and `exit` is easy to lose track of.                                                   |
| [direnv](https://direnv.net)            | Great for variables per folder. It does not load aliases or functions, or switch by name anywhere.    |

With pz you switch by name or by folder, `pz status` shows what is active, and `pz off` puts it back.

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

Download the [latest release](https://github.com/rayanparsa/pz/releases/latest). On a Mac with Apple silicon:

```bash
curl -fsSL https://github.com/rayanparsa/pz/releases/latest/download/pz_darwin_arm64.tar.gz | tar -xz pz
sudo mkdir -p /usr/local/bin && sudo mv pz /usr/local/bin/
```

Use `pz_darwin_amd64` on an Intel Mac, and `pz_linux_amd64` or `pz_linux_arm64` on Linux. There are `.deb` and `.rpm`
packages too, and `checksums.txt` to verify a download. Or build it with Go:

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

`pz use` without a name lets you pick one:

<img src="docs/assets/picker.svg" alt="pz use shows the profiles with their descriptions and the cursor on the default one" width="480">

## Documentation

- [Profiles](docs/profiles.md): writing them, child shells, stacking
- [Folders](docs/folders.md): load a profile on `cd`
- [.env files](docs/dotenv.md): approval, blocked keys, rules per folder
- [Config](docs/config.md): every key, with an [example](examples/config.yaml)
- [Commands](docs/commands.md): every command, exit codes and variables
- [Sync with git](docs/sync.md): the same profiles on every machine
- [Development](docs/development.md): build, test and release

## Known limitations

- If two stacked profiles set a variable to the *same* value, unloading the lower one takes that value away.
- Profiles are not loaded in shells without the integration, such as scripts. Use `pz exec` there.
- PowerShell and Windows are not supported yet.

## License

[MIT](LICENSE)

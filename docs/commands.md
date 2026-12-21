# Commands

`pz` on its own shows the menu, and `pz <command> --help` the details.

<img src="assets/help.svg" alt="The pz menu: every command with a one-line description, grouped by switch, profiles, .env and tool" width="681">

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

## Variables

| Variable                 | Meaning                                                |
|--------------------------|--------------------------------------------------------|
| `PZ_HOME`                | The pz folder, instead of `~/.pz`.                     |
| `PZ_DISABLE`             | Set it to skip pz when a shell starts.                 |
| `PZ_PROFILE`, `PZ_LABEL` | The loaded profiles, for prompts. Stacked: `work+aws`. |
| `PZ_RELOAD`              | Set while a child shell loads a profile again.         |

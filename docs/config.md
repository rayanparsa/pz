# Config

`~/.pz/config.yaml` is optional: without it, every file in `profiles/` is a profile. `pz config edit` creates and checks
it. See [examples/config.yaml](../examples/config.yaml) for every key.

## Settings

These go under `settings`:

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

Where no one can answer (no terminal, or VS Code reading your shell's variables), `prompt` acts like `default`.

## Profile keys

These go under `profiles`, below the name of the profile:

| Profile key   | Meaning                                                                  |
|---------------|--------------------------------------------------------------------------|
| `default`     | Load it in new terminals. One profile only.                              |
| `shared`      | Load it under every other profile. One profile only.                     |
| `dirs`        | Folders that load it.                                                    |
| `description` | Shown in `pz ls`, the picker and tab completion.                         |
| `label`       | Shorter name for the prompt.                                             |
| `file`        | File name in `profiles_dir`, when it is not the profile's name.          |
| `enabled`     | `false` hides the profile and blocks loading it.                         |

`pz ls` shows the result:

<img src="assets/ls.svg" alt="pz ls lists four profiles with their descriptions and folders, and marks the loaded default one" width="580">

The `dotenvs` section is described in [.env files](dotenv.md#rules-per-folder).

Next: [Commands](commands.md)

# .env files

pz loads the nearest `.env` in this folder or a parent, and unloads it when you leave.

A `.env` often comes with a repo you just cloned, so pz asks first:

<img src="assets/env.svg" alt="Entering a folder with a new .env prints a notice, pz allow loads its two variables, and leaving the folder unloads them" width="563">

- pz asks again when the file changes. `pz deny` takes the approval back.
- Folders under `settings.trusted_dirs` need no approval.
- Files are `KEY=value` lines with `export`, quotes, comments and `$VAR`. Commands in them are never run.
- `PATH`, `HOME`, `LD_*`, `DYLD_*`, `BASH_ENV`, `PROMPT_COMMAND` and similar keys are always ignored, with a warning.
  Other tools read other variables (`NODE_OPTIONS`, `GIT_SSH_COMMAND`), so look at a file before you allow it.

## Rules per folder

By default this works in every folder. A `dotenvs` section replaces that with your own rules:

| Key       | Default  | Meaning                                                                                                          |
|-----------|----------|------------------------------------------------------------------------------------------------------------------|
| `dirs`    |          | Folders the rule is for. The longest match wins. One rule can leave it out: it covers all other folders.          |
| `files`   | `[.env]` | File names to load. Later ones win.                                                                              |
| `scope`   | `tree`   | `tree` keeps the file loaded in subfolders, `dir` only in its own folder.                                        |
| `enabled` | `true`   | `false` means: never load a `.env` in these folders.                                                             |

`dotenvs: {}` turns `.env` loading off.

Next: [Config](config.md)

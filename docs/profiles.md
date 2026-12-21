# Profiles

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

## Child shells

Child shells (a new tmux pane, `zsh` in zsh) inherit variables but not aliases and functions, so pz sources the same
profiles again there, with `PZ_RELOAD=1`. Guard what should run once:

```bash
if [[ -z "${PZ_RELOAD-}" ]]; then aws sso login --profile work; fi
```

## Stacking

Profiles stack, and come off in any order:

<img src="assets/stack.svg" alt="pz add aws-prod loads a second profile on top of work, and pz off work unloads only the lower one" width="480">

Mark one profile with `shared: true` in the [config](config.md), and it loads under every other one.
`pz use --no-shared` skips it once.

Next: [Folders](folders.md)

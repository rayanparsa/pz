#!/usr/bin/env bash
# End-to-end tests: real bash and zsh, isolated HOME.
# Usage: test/e2e/run.sh path/to/pz [bash|zsh]   (default: both)
set -u
PZ_BIN="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
only="${2-}"
fail=0
count=0
TMP="$(cd "$(mktemp -d)" && pwd -P)"
trap 'rm -rf "$TMP"' EXIT

unset PZ_HOME PZ_DISABLE PZ_STATE PZ_PROFILE PZ_LABEL PZ_SHELL
export NO_COLOR=1 SHELL_SESSIONS_DISABLE=1
unset FORCE_COLOR

setup() { # shell
  sh="$1"
  export HOME="$TMP/$sh"
  export ZDOTDIR="$HOME"
  mkdir -p "$HOME/.pz/profiles" "$HOME/work/acme/api" "$HOME/work/globex" \
    "$HOME/trusted/app/sub" "$HOME/trusted/two" "$HOME/off" "$HOME/repo/sub" "$HOME/bin"
  ln -s "$PZ_BIN" "$HOME/bin/pz"
  echo "skip_global_compinit=1" > "$HOME/.zshenv" # Ubuntu's /etc/zsh/zshrc runs compinit
  export PATH="$HOME/bin:/usr/bin:/bin:/usr/local/bin"
  export K=orig
  cd "$HOME" || exit 1
  local p="$HOME/.pz/profiles"
  echo 'export BASE=1; alias b="echo base"' > "$p/base.sh"
  echo 'export HOMEPROF=1' > "$p/home.sh"
  cat > "$p/dev.sh" <<'P'
export K=dev DEV=1 TEXT="line1
it's line2"
export PATH="/opt/dev/bin:$PATH"
alias ll='ls -la' d='echo dev'
greet() { echo "hi from dev"; }
tpl() { echo "dev tpl"; }
export RELOADED="${PZ_RELOAD-no}"
pz_unload() { echo "dev-hook"; }
P
  cat > "$p/prod.sh" <<'P'
export K=prod PROD=1
export PATH="$PATH:/opt/prod/bin"
alias ll='ls -prod'
greet() { echo "hi from prod"; }
pz_unload() { echo "prod-hook"; }
P
  echo 'export ACME=1 K=acme' > "$p/acme.sh"
  echo 'export GLOBEX=1' > "$p/globex.sh"
  echo 'export BAD=1; return 3' > "$p/bad.sh"
  echo 'export SECRET_TOKEN=abcdefghijklmnopqrstuvwxyz DB=postgres://me:hunter2@db/x' > "$p/sec.sh"
  echo 'export OFF=1' > "$p/disabled.sh"
  config ""
  printf 'K=env\nURL="$HOME/x"\nPATH=/evil\nDYLD_INSERT_LIBRARIES=/evil\n' > "$HOME/trusted/app/.env"
  echo 'TWO=2' > "$HOME/trusted/two/.env"
  echo 'NOPE=1' > "$HOME/off/.env"
  echo 'REPO=1' > "$HOME/repo/.env"
  if [[ "$sh" == zsh ]]; then rc="$HOME/.zshrc"; else rc="$HOME/.bashrc"; fi
  cat > "$rc" <<R
alias ll='ls -l'
greet() { echo original; }
tpl() { cat <<X
}
tail
X
}
eval "\$(pz init $sh)"
R
  cat > "$HOME/lib.sh" <<'L'
# cd as a person would: bash only notices at the next prompt.
go() { cd "$@" || return; [ -z "${BASH_VERSION-}" ] || _pz_prompt_command; }
has() { case ":$PATH:" in *":$1:"*) echo yes ;; *) echo no ;; esac; }
child() { if [ -n "${BASH_VERSION-}" ]; then bash --rcfile ~/.bashrc -i -c ". ~/lib.sh; $1"; else zsh -i -c ". ~/lib.sh; $1"; fi; }
L
}

config() { # extra settings
  cat > "$HOME/.pz/config.yaml" <<C
version: 1
settings:
  trusted_dirs: [~/trusted, ~/off]
$1
profiles:
  base: {shared: true}
  home: {default: true, label: HOME}
  acme: {label: ACME, dirs: [~/work/acme]}
  globex: {dirs: [~/work/globex]}
  disabled: {enabled: false}
dotenvs:
  everywhere: {}
  off: {enabled: false, dirs: [~/off]}
C
}

run() { # script, prints KEY=VALUE lines
  if [[ "$sh" == zsh ]]; then
    out="$(zsh -i -c ". ~/lib.sh
$1" 2>&1)"
  else
    out="$(bash --rcfile "$HOME/.bashrc" -i -c ". ~/lib.sh
$1" 2>&1)"
  fi
}

check() { # name, expected; the name is also the key of the output line
  local got
  got="$(printf '%s\n' "$out" | sed -n "s/^$1=//p" | head -1)"
  count=$((count + 1))
  if [[ "$2" == "$got" ]]; then
    echo "ok   $sh: $1"
  else
    echo "FAIL $sh: $1: expected [$2] got [$got]"
    fail=1
  fi
}

contains() { # name, text that must be in the output
  count=$((count + 1))
  if [[ "$out" == *"$2"* ]]; then
    echo "ok   $sh: $1"
  else
    echo "FAIL $sh: $1: no [$2] in:"
    printf '%s\n' "$out"
    fail=1
  fi
}

lacks() { # name, text that must not be in the output
  count=$((count + 1))
  if [[ "$out" != *"$2"* ]]; then
    echo "ok   $sh: $1"
  else
    echo "FAIL $sh: $1: found [$2]"
    fail=1
  fi
}

suite() {
  setup "$1"

  # Switching, stacking and clean unloads.
  run '
echo "start=$PZ_PROFILE/$PZ_LABEL/$BASE/$HOMEPROF"
pz dev; echo "switch=$PZ_PROFILE/$K/${HOMEPROF-unset}/$BASE"
echo "multiline=$(printf %s "$TEXT" | tr "\n" ,)"
pz add prod; echo "stack=$PZ_PROFILE/$K/$DEV/$PROD"
echo "stack_fn=$(greet)"
pz off dev; echo "off_middle=$PZ_PROFILE/$K/${DEV-unset}/$(has /opt/dev/bin)/$(greet)"
pz off prod; echo "off_all_layers=${PZ_PROFILE-unset}/$K/$(has /opt/prod/bin)/$(greet)/$BASE"
echo "alias_back=$(alias ll | sed "s/^alias //")"
echo "heredoc_back=$(tpl | tr "\n" ,)"
pz use dev prod; pz off; echo "off=${PZ_PROFILE-unset}/$K/${BASE-unset}/${PZ_STATE-unset}"
pz use dev --no-shared; echo "no_shared=$K/${BASE-unset}"
export K=mine PATH="/nvm:$PATH"; pz off
echo "user_change=$K/$(has /nvm)/$(has /opt/dev/bin)"
pz typo; echo "typo=$?/${PZ_PROFILE-unset}"
pz use disabled; echo "disabled=$?"
pz use bad; echo "bad=$PZ_PROFILE/$BAD"
pz use dev; echo "export K=dev2" >> ~/.pz/profiles/dev.sh; pz reload; echo "reload=$K/$(has /opt/dev/bin)"
pz off; echo "reload_off=$K"
grep -v dev2 ~/.pz/profiles/dev.sh > ~/dev.tmp; mv ~/dev.tmp ~/.pz/profiles/dev.sh
pz off nothere; echo "off_unknown=$?"
pz current; echo "current_none=$?"
pz use --help >/dev/null; echo "help=$?/${PZ_PROFILE-unset}"
'
  check start "home/HOME/1/1"
  check switch "dev/dev/unset/1"
  check multiline "line1,it's line2"
  check stack "dev+prod/prod/1/1"
  check stack_fn "hi from prod"
  check off_middle "prod/prod/unset/no/hi from prod"
  check off_all_layers "unset/orig/no/original/1"
  check alias_back "ll='ls -l'"
  check heredoc_back "},tail,"
  check off "unset/orig/unset/unset"
  check no_shared "dev/unset"
  check user_change "mine/yes/no"
  check typo "1/unset"
  check disabled "1"
  check bad "bad/1"
  check reload "dev2/yes"
  check reload_off "mine"
  check off_unknown "1"
  check current_none "1"
  check help "0/unset"
  contains "unload hooks run" "dev-hook"
  contains "typo message" 'no command or profile called "typo"'
  contains "kept warning" "kept K: changed since dev was loaded"
  contains "summary" "dev  +3 vars · ~2 vars · 2 aliases · 2 functions"

  # Folders.
  run '
go ~/work/acme/api; echo "enter=$PZ_PROFILE/$K/${HOMEPROF-unset}"
go ~/work/globex; echo "next_claim=$PZ_PROFILE/${ACME-unset}"
go ~; echo "leave=$PZ_PROFILE/${GLOBEX-unset}/$HOMEPROF"
pz dev; go ~/work/acme; echo "manual_wins=$PZ_PROFILE"
pz off; echo "off_here=${PZ_PROFILE-unset}"
go api; echo "off_stays=${PZ_PROFILE-unset}"
go ~; echo "off_leave=${PZ_PROFILE-unset}"
go ~/work/acme; echo "enter_again=$PZ_PROFILE"
'
  check enter "acme/acme/unset"
  check next_claim "globex/unset"
  check leave "home/unset/1"
  check manual_wins "dev"
  check off_here "unset"
  check off_stays "unset"
  check off_leave "unset"
  check enter_again "acme"

  cd "$HOME/work/acme" || exit 1
  run 'echo "start_claimed=$PZ_PROFILE"; go ~; echo "start_leave=$PZ_PROFILE"'
  check start_claimed "acme"
  check start_leave "home"
  cd "$HOME" || exit 1
  config "  on_leave: keep"
  run 'go ~/work/acme; go ~; echo "keep=$PZ_PROFILE"; go ~/work/globex; echo "keep_next=$PZ_PROFILE"'
  check keep "acme"
  check keep_next "globex"
  config "  on_leave: default"
  run 'pz off; go ~/work/acme; go ~; echo "leave_default=$PZ_PROFILE"'
  check leave_default "home"

  # .env files.
  config ""
  run '
go ~/trusted/app; echo "env=$K/$URL/$(has /evil)/${DYLD_INSERT_LIBRARIES-unset}"
go sub; echo "env_sub=$K"
pz dev; echo "env_profile_over=$K"
pz off; echo "env_after_off=$K"
go ~/trusted/two; echo "env_next=$K/$TWO"
go ~/off; echo "env_disabled=${TWO-unset}/${NOPE-unset}"
go ~/trusted/app; pz dev; pz off; go ~; echo "env_no_leak=$K"
go ~/repo; echo "untrusted=${REPO-unset}"
go sub; go ..
pz allow; echo "allowed=$REPO"
echo "REPO=2" > ~/repo/.env; go ~; go ~/repo; echo "changed=${REPO-unset}"
pz allow; echo "allowed_again=$REPO"
pz deny; echo "denied=${REPO-unset}"
'
  check env "env/$HOME/x/no/unset"
  check env_sub "env"
  check env_profile_over "dev"
  check env_after_off "env"
  check env_next "orig/2"
  check env_disabled "unset/unset"
  check env_no_leak "orig"
  check untrusted "unset"
  check allowed "1"
  check changed "unset"
  check allowed_again "2"
  check denied "unset"
  contains "blocked keys warning" "ignored PATH, DYLD_INSERT_LIBRARIES"
  count=$((count + 1))
  if [[ "$(grep -c 'is not loaded: you have not allowed it yet' <<< "$out")" == 3 ]]; then
    echo "ok   $sh: untrusted notice shown once per version"
  else
    echo "FAIL $sh: untrusted notice repeated or missing"
    printf '%s\n' "$out"
    fail=1
  fi

  # Child shells.
  run '
pz use dev; go ~/trusted/app
child "echo \"child=\$PZ_PROFILE/\$K/\$RELOADED/\$(greet)\"; echo \"child_path=\$(echo \$PATH | tr : \"\\n\" | grep -c opt/dev)\"; pz off; echo \"child_off=\$K/\$(greet)/\$(has /opt/dev/bin)\"; go ~; echo \"child_out=\$K\""
echo "parent=$K/$(greet)"
pz exec prod -- sh -c "echo exec=\$K/\$PROD/\${DEV-unset}/\$BASE/\$PZ_PROFILE; exit 7"; echo "exec_status=$?"
pz exec prod -- '"$sh"' -i -c "echo exec_shell=\$PZ_PROFILE"
'
  check child "dev/env/1/hi from dev"
  check child_path "1"
  check child_off "env/original/no"
  check child_out "orig"
  check parent "env/hi from dev"
  check exec "prod/1/unset/1/prod"
  check exec_status "7"
  check exec_shell "prod"

  # Startup modes, without a person there.
  config "  startup: none"
  run 'echo "none=${PZ_PROFILE-unset}/$BASE"; go ~/work/acme; echo "none_cd=$PZ_PROFILE"; go ~; echo "none_leave=${PZ_PROFILE-unset}"'
  check none "unset/1"
  check none_cd "acme"
  check none_leave "unset"
  config "  startup: prompt"
  run 'echo "prompt_no_tty=$PZ_PROFILE"'
  check prompt_no_tty "home"
  out="$(PZ_DISABLE=1; export PZ_DISABLE; run 'echo "disabled_env=${PZ_PROFILE-unset}"'; printf '%s' "$out")"
  check disabled_env "unset"
  config "  quiet: true"
  run 'pz dev; pz off'
  lacks "quiet" "✓"
  echo 'nope: 1' >> "$HOME/.pz/config.yaml"
  run 'echo "broken_config=ok"'
  check broken_config "ok"
  contains "broken config reported" "field nope not found"

  # Looking and managing files.
  config "  prompt: {mode: ps1}"
  run '
PS1x="$PS1"; pz use sec; case "$PS1" in "[sec] "*) echo "ps1=yes" ;; esac
pz status; pz ls; pz diff dev
pz off; case "$PS1" in "["*) echo "ps1_off=no" ;; *) echo "ps1_off=yes" ;; esac
pz new tmp.local --no-edit; pz cp dev dev2; pz mv dev2 dev3; pz rm dev3 </dev/null; echo "rm_asks=$?"
pz rm dev3 --yes; pz path dev3; echo "rm=$?"
pz new dev --no-edit; echo "new_taken=$?"
pz ls --json | grep -c "\"name\"" | sed "s/^/json=/"
pz ls --nope; echo "usage=$?"
'
  check ps1 "yes"
  check ps1_off "yes"
  check rm_asks "1"
  check rm "1"
  check new_taken "1"
  check json "10"
  check usage "64"
  contains "status masks secrets" "SECRET_TOKEN=abcdefg****"
  contains "status masks URL passwords" "postgres://me:****@db/x"
  lacks "no secret shown" "hunter2"
  contains "diff shows PATH entries" "~ PATH  +/opt/dev/bin"

  # git sync between two homes.
  if command -v git >/dev/null; then
    export GIT_CONFIG_GLOBAL="$HOME/gitconfig"
    printf '[user]\nname = t\nemail = t@example.com\n[init]\ndefaultBranch = main\n' > "$GIT_CONFIG_GLOBAL"
    git init -q --bare "$HOME/remote.git"
    config ""
    run '
pz git status; echo "git_unlinked=$?"
pz link ~/remote.git >/dev/null 2>&1; echo "link=$?"
pz git ls-files | grep -c -e local.sh -e allowed | sed "s/^/ignored=/"
export PZ_HOME=~/second
pz link ~/remote.git >/dev/null; echo "link_second=$?/$(pz path dev | sed "s|$HOME||")"
echo "export FROM_SECOND=1" >> ~/second/profiles/dev.sh; pz push >/dev/null; echo "push=$?"
unset PZ_HOME
pz pull >/dev/null; pz dev; echo "pull=$FROM_SECOND"
'
    check git_unlinked "1"
    check link "0"
    check ignored "0"
    check link_second "0//second/profiles/dev.sh"
    check push "0"
    check pull "1"
    unset GIT_CONFIG_GLOBAL
  fi

  if [[ "$sh" == bash ]]; then
    run '(exit 3); eval "$PROMPT_COMMAND"; echo "prompt_status=$?"'
    check prompt_status "3"
  fi
}

for s in zsh bash; do
  [[ -z "$only" || "$only" == "$s" ]] || continue
  if command -v "$s" >/dev/null; then suite "$s"; else echo "skip $s (not installed)"; fi
done
echo "$count checks"
exit $fail

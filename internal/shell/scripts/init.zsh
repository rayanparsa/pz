# pz shell integration for zsh.
# Add to ~/.zshrc, after compinit if you use it:
#   eval "$(pz init zsh)"

__pz_bin=@PZ_BIN@
__pz_prompt_mode=@PZ_PROMPT_MODE@
__pz_defs=
zmodload zsh/parameter 2>/dev/null

# Print pz's own record, then every alias and function, NUL-terminated.
_pz_state() {
  local n
  printf '%s\0' "$__pz_defs"
  for n in ${(k)aliases}; do
    printf 'A\037%s\037%s\0' "$n" "${aliases[$n]}"
  done
  for n in ${(k)functions}; do
    printf 'F\037%s\037%s\0' "$n" "${functions[$n]}"
  done
}

# Renames a profile's pz_unload to $1.
_pz_keep_hook() {
  functions[$1]="${functions[pz_unload]}"
  unset -f pz_unload
}

_pz_prompt_update() {
  [[ "$__pz_prompt_mode" == ps1 ]] || return 0
  if [[ -z "${__pz_orig_ps1+x}" ]]; then
    __pz_orig_ps1="$PS1"
  fi
  PS1="$("$__pz_bin" __prompt)$__pz_orig_ps1"
}

# Runs a pz command that answers with code for this shell.
_pz_plan() {
  local __pz_out
  __pz_out="$(_pz_state | PZ_SHELL=zsh "$__pz_bin" __plan "$@")" || return $?
  eval "$__pz_out"
  _pz_prompt_update
}

# _pz_source NAME FILE MODE HOOK: loads a profile and records what it changed.
_pz_source() {
  local __pz_name="$1" __pz_file="$2" __pz_mode="$3" __pz_snap __pz_rc __pz_out
  __pz_snap="$(_pz_state | PZ_SHELL=zsh "$__pz_bin" __snapshot)" || return 1
  if [[ "$__pz_mode" == reload ]]; then
    export PZ_RELOAD=1
  fi
  source "$__pz_file"
  __pz_rc=$?
  unset PZ_RELOAD
  if typeset -f pz_unload >/dev/null 2>&1; then
    _pz_keep_hook "$4"
  fi
  __pz_out="$(_pz_state | PZ_SHELL=zsh "$__pz_bin" __record --name "$__pz_name" --file "$__pz_file" --snapshot "$__pz_snap" --status "$__pz_rc" --mode "$__pz_mode")" || return 1
  eval "$__pz_out"
}

# Runs when the folder changes. The first call is cheap: it only looks at
# the folder. The shell's functions are read when a profile has to change.
_pz_hook() {
  local __pz_out
  __pz_out="$(PZ_SHELL=zsh "$__pz_bin" __hook "$@")" && eval "$__pz_out"
}

_pz_chpwd() { _pz_hook; }

pz() {
  local __pz_arg
  for __pz_arg in "$@"; do
    case "$__pz_arg" in
      -h|--help) PZ_SHELL=zsh "$__pz_bin" "$@"; return ;;
      --) break ;;
    esac
  done
  case "${1-}" in
    use|add|off|reload)
      _pz_plan "$@"
      ;;
    unload)
      shift
      _pz_plan off "$@"
      ;;
    allow|deny)
      PZ_SHELL=zsh "$__pz_bin" "$@" && _pz_hook --recheck
      ;;
    ''|-*|__*|@PZ_COMMANDS@)
      PZ_SHELL=zsh "$__pz_bin" "$@"
      ;;
    *)
      _pz_plan use --shortcut "$@"
      ;;
  esac
}

if [[ -o interactive && -z "${PZ_DISABLE-}" ]]; then
  if (( ${+functions[compdef]} )); then
@PZ_COMPLETION@
  fi
  __pz_start="$(PZ_SHELL=zsh "$__pz_bin" __startup)" && eval "$__pz_start"
  unset __pz_start
  _pz_prompt_update
  autoload -Uz add-zsh-hook
  add-zsh-hook chpwd _pz_chpwd
fi

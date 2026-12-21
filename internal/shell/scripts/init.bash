# pz shell integration for bash.
# Add to ~/.bashrc (and source ~/.bashrc from ~/.bash_profile on macOS):
#   eval "$(pz init bash)"

__pz_bin=@PZ_BIN@
__pz_prompt_mode=@PZ_PROMPT_MODE@
__pz_defs=

# Print pz's own record, a NUL byte, every alias, a NUL byte, then every
# function followed by a NUL.
_pz_state() {
  local __pz_fn
  printf '%s\0' "$__pz_defs"
  alias -p
  printf '\0'
  compgen -A function | while IFS= read -r __pz_fn; do
    declare -f -- "$__pz_fn"
    printf '\0'
  done
}

# Renames a profile's pz_unload to $1.
_pz_keep_hook() {
  local __pz_def
  __pz_def="$(declare -f pz_unload)"
  eval "$1${__pz_def#pz_unload}"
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
  __pz_out="$(_pz_state | PZ_SHELL=bash "$__pz_bin" __plan "$@")" || return $?
  eval "$__pz_out"
  _pz_prompt_update
}

# _pz_source NAME FILE MODE HOOK: loads a profile and records what it changed.
_pz_source() {
  local __pz_name="$1" __pz_file="$2" __pz_mode="$3" __pz_snap __pz_rc __pz_out
  __pz_snap="$(_pz_state | PZ_SHELL=bash "$__pz_bin" __snapshot)" || return 1
  if [[ "$__pz_mode" == reload ]]; then
    export PZ_RELOAD=1
  fi
  source "$__pz_file"
  __pz_rc=$?
  unset PZ_RELOAD
  if typeset -f pz_unload >/dev/null 2>&1; then
    _pz_keep_hook "$4"
  fi
  __pz_out="$(_pz_state | PZ_SHELL=bash "$__pz_bin" __record --name "$__pz_name" --file "$__pz_file" --snapshot "$__pz_snap" --status "$__pz_rc" --mode "$__pz_mode")" || return 1
  eval "$__pz_out"
}

# Runs when the folder changes. The first call is cheap: it only looks at
# the folder. The shell's functions are read when a profile has to change.
_pz_hook() {
  local __pz_out
  __pz_out="$(PZ_SHELL=bash "$__pz_bin" __hook "$@")" && eval "$__pz_out"
}

_pz_prompt_command() {
  local __pz_status=$? # keep $? intact for the user's prompt
  if [[ "$PWD" != "${__pz_last_pwd-}" ]]; then
    __pz_last_pwd="$PWD"
    _pz_hook
  fi
  return $__pz_status
}

pz() {
  local __pz_arg
  for __pz_arg in "$@"; do
    case "$__pz_arg" in
      -h|--help) PZ_SHELL=bash "$__pz_bin" "$@"; return ;;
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
      PZ_SHELL=bash "$__pz_bin" "$@" && _pz_hook --recheck
      ;;
    ''|-*|__*|@PZ_COMMANDS@)
      PZ_SHELL=bash "$__pz_bin" "$@"
      ;;
    *)
      _pz_plan use --shortcut "$@"
      ;;
  esac
}

if [[ $- == *i* && -z "${PZ_DISABLE-}" ]]; then
  if declare -F _get_comp_words_by_ref >/dev/null; then # from bash-completion
@PZ_COMPLETION@
  fi
  __pz_start="$(PZ_SHELL=bash "$__pz_bin" __startup)" && eval "$__pz_start"
  unset __pz_start
  _pz_prompt_update
  __pz_last_pwd="$PWD"
  PROMPT_COMMAND="_pz_prompt_command${PROMPT_COMMAND:+;$PROMPT_COMMAND}"
fi

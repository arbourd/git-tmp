#compdef git-tmp

_git_tmp_paths() {
    local -a paths
    paths=("${(@f)$(git "${git_tmp_directories[@]}" tmp --complete "$PREFIX" 2>/dev/null)}")
    compadd -S "" -- ${(M)paths:#*/}
    compadd -- ${paths:#*/}
}

_git_tmp() {
    emulate -L zsh
    eval "$_comp_setup"
    local -a words=( "${words[@]}" )
    local CURRENT=$CURRENT
    if [[ $words[1] == tmp ]] && (( ${+opt_args[-c]} || ${+opt_args[--config-env]} ||
          ${+opt_args[--git-dir]} || ${+opt_args[--work-tree]} ||
          ${+opt_args[--namespace]} || ${+opt_args[--bare]} )); then
        _ret=0
        return 0
    fi
    if [[ -n ${__git_cmd_idx-} ]]; then
        local i
        for ((i = 2; i <= __git_cmd_idx; i++)); do
            case "$words[i]" in
                -C) ((i++)) ;;
                -c*|--config-env*|--git-dir*|--work-tree*|--namespace*|--bare)
                    _ret=0
                    return 0 ;;
            esac
        done
    fi
    local -a git_tmp_directories
    if (( ${#__git_C_args[@]} )); then
        git_tmp_directories=( "${(@)__git_C_args}" )
    elif [[ -n ${opt_args[-C]-} ]]; then
        git_tmp_directories=( -C "${(Q)opt_args[-C]}" )
    fi
    if [[ -n ${__git_cmd_idx-} ]]; then
        words=( "${words[@]:$__git_cmd_idx}" )
        CURRENT=$((cword - __git_cmd_idx + 1))
    fi
    local -a options
    options=(
        '(-h --help)'{-h,--help}'[Show help]'
        '(-v --version)'{-v,--version}'[Show version]'
    )
    case "$words[2]" in
        ls) options+=('--all[List entries in every worktree]' '--json[Print entries as JSON]') ;;
        rm) options+=('--force[Remove pinned paths]' '*:path:_git_tmp_paths') ;;
        prune) options+=('*--older[Set the minimum age]:age:' '-n[Show what prune would remove]') ;;
        path|pin|unpin) options+=('2:path:_git_tmp_paths') ;;
    esac
    _arguments -S "${options[@]}" '1:command:(ls path pin unpin rm prune)'
    # The Git wrapper falls back to files unless this command handles the request.
    if [[ -n ${__git_cmd_idx-} ]]; then
        _ret=0
    fi
    return 0
}

_git-tmp() { _git_tmp "$@"; }

if (( ${+compstate} )); then
    _git_tmp "$@"
elif (( ${+functions[compdef]} )); then
    compdef _git_tmp git-tmp
fi

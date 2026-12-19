if (( BASH_VERSINFO[0] < 4 )); then
    return
fi

# Decode shell quoting without expanding the word.
_git_tmp_unquote() {
    local word=$1 quote="" char i escape decoded
    REPLY=""
    REPLY_RETAINED=""
    for ((i = 0; i < ${#word}; i++)); do
        char=${word:i:1}
        if [[ $quote == ansi ]]; then
            if [[ $char == "'" ]]; then
                quote=""
            elif [[ $char == \\ && ${word:i+1} =~ ^(x[[:xdigit:]]{1,2}|u[[:xdigit:]]{1,4}|U[[:xdigit:]]{1,8}|[0-7]{1,3}|[abefnrtvE\\]) ]]; then
                escape=${BASH_REMATCH[1]}
                [[ $escape != [0-7]* ]] || escape=0$escape
                printf -v decoded '%b' "\\$escape"
                REPLY+=$decoded
                ((i += ${#BASH_REMATCH[1]}))
            elif [[ $char == \\ && ( ${word:i+1:1} == "'" || ${word:i+1:1} == '"' || ${word:i+1:1} == '?' ) ]]; then
                ((i++))
                REPLY+=${word:i:1}
            else
                REPLY+=$char
            fi
        elif [[ $quote == "'" ]]; then
            if [[ $char == "'" ]]; then quote=""; else REPLY+=$char; fi
        elif [[ $char == \\ ]]; then
            if (( i + 1 < ${#word} )); then
                ((i++))
                char=${word:i:1}
                if [[ $quote == '"' && $char != '$' && $char != '`' && $char != '"' && $char != '\' && $char != $'\n' ]]; then
                    REPLY+='\'
                fi
                REPLY+=$char
            fi
        elif [[ -n $quote ]]; then
            if [[ $char == "$quote" ]]; then quote=""; else REPLY+=$char; fi
        elif [[ $char == '$' && ${word:i+1:1} == "'" ]]; then
            REPLY_RETAINED=$REPLY
            quote=ansi
            ((i++))
        elif [[ $char == "'" || $char == '"' ]]; then
            REPLY_RETAINED=$REPLY
            quote=$char
        else
            REPLY+=$char
        fi
    done
    REPLY_QUOTE=$quote
}

_git_tmp() {
    local start=1 i index=$COMP_CWORD command options
    local candidate positional=0 paths=0
    local -a args=()
    if [[ -n ${__git_cmd_idx-} ]]; then
        args=("${words[@]}")
        index=$cword
        start=$((__git_cmd_idx + 1))
        COMPREPLY=()
        compopt +o default +o bashdefault +o nospace 2>/dev/null
        for ((i = 1; i < __git_cmd_idx; i++)); do
            case "${args[i]}" in
                -C) ((i++)) ;;
                -c*|--config-env*|--git-dir*|--work-tree*|--namespace*|--bare) return ;;
            esac
        done
    elif declare -F _get_comp_words_by_ref >/dev/null; then
        local words cword
        _get_comp_words_by_ref -n =: words cword
        args=("${words[@]}")
        index=$cword
    else
        # Rejoin punctuation tokens when bash-completion is absent.
        local word last previous_word separators adjacent
        local remaining=${COMP_LINE:0:COMP_POINT}
        separators=${COMP_WORDBREAKS//[^=:]/}
        for ((i = 0; i <= COMP_CWORD; i++)); do
            word=${COMP_WORDS[i]}
            adjacent=1
            if [[ $remaining == [[:space:]]* ]]; then
                adjacent=0
                remaining=${remaining#"${remaining%%[![:space:]]*}"}
            fi
            if [[ $remaining == "$word"* ]]; then
                remaining=${remaining#"$word"}
            else
                remaining=""
            fi
            last=$((${#args[@]} - 1))
            previous_word=""
            (( i > 0 )) && previous_word=${COMP_WORDS[i-1]}
            if (( last >= 1 && adjacent )) && [[ -n $separators ]] &&
                [[ ( -n $word && ${word//[^$separators]/} == "$word" ) ||
                   ( -n $previous_word && ${previous_word//[^$separators]/} == "$previous_word" ) ]]; then
                args[last]+=$word
            else
                args+=("$word")
            fi
        done
        index=$((${#args[@]} - 1))
    fi
    COMPREPLY=()
    options='-h --help -v --version'
    if (( index == start )); then
        options="ls path pin unpin rm prune $options"
    else
        command=${args[start]}
        for ((i = start + 1; i < index; i++)); do
            if (( positional )); then
                ((paths++))
                continue
            fi
            case "${args[i]}" in
                --) positional=1 ;;
                --older)
                    [[ $command == prune ]] || continue
                    ((i++))
                    (( i == index )) && return
                    ;;
                -*) ;;
                *) ((paths++)) ;;
            esac
        done
        case "$command" in
            ls) options="$options --all --json" ;;
            rm) options="$options --force" ;;
            prune) options="$options --older -n" ;;
            path|pin|unpin) ;;
            *) return ;;
        esac
        if (( positional )) || [[ ${args[index]} != -* ]]; then
            case "$command" in
                rm) ;;
                path|pin|unpin) (( paths == 0 )) || return ;;
                *) return ;;
            esac
            # Readline replaces only the portion of the word after the last word break.
            local prefix=${args[index]} raw_word=${COMP_WORDS[COMP_CWORD]} replacement_prefix=""
            if [[ $prefix != "$raw_word" && $prefix == *"$raw_word" ]]; then
                replacement_prefix=${prefix%"$raw_word"}
                if [[ -n $raw_word && ${raw_word//[^=:]/} == "$raw_word" ]]; then
                    replacement_prefix=$prefix
                fi
            fi
            local REPLY REPLY_QUOTE REPLY_RETAINED
            _git_tmp_unquote "$replacement_prefix"
            replacement_prefix=$REPLY
            _git_tmp_unquote "$prefix"
            if [[ -n $REPLY_QUOTE && ${#REPLY_RETAINED} -gt ${#replacement_prefix} ]]; then
                replacement_prefix=$REPLY_RETAINED
            fi
            while IFS= read -r candidate; do
                COMPREPLY+=("${candidate#"$replacement_prefix"}")
            done < <(git "${__git_C_args[@]}" tmp --complete "$REPLY" 2>/dev/null)
            compopt -o filenames 2>/dev/null
            if [[ ${#COMPREPLY[@]} -eq 1 && ${COMPREPLY[0]} == */ ]]; then
                compopt -o nospace 2>/dev/null
            fi
            return
        fi
    fi
    while IFS= read -r candidate; do
        COMPREPLY+=("$candidate")
    done < <(compgen -W "$options" -- "${args[index]}")
}
complete -F _git_tmp git-tmp

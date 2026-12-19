function __fish_git_tmp_at
    set -l words (commandline -opc)
    if test "$argv[1]" = command
        test (count $words) -eq 1
    else
        test "$words[2]" = "$argv[1]"
        and not contains -- -- $words
        and test "$words[-1]" != --older
    end
end

complete -c git-tmp -f
complete -c git-tmp -o h -l help -d 'Show help'
complete -c git-tmp -o v -l version -d 'Show version'
complete -c git-tmp -n '__fish_git_tmp_at command' -a ls -d 'List entries'
complete -c git-tmp -n '__fish_git_tmp_at ls' -l all -d 'List entries in every worktree'
complete -c git-tmp -n '__fish_git_tmp_at ls' -l json -d 'Print entries as JSON'
complete -c git-tmp -n '__fish_git_tmp_at command' -a path -d 'Print a path in the store'
complete -c git-tmp -n '__fish_git_tmp_at command' -a pin -d 'Protect a path'
complete -c git-tmp -n '__fish_git_tmp_at command' -a unpin -d 'Remove path protection'
complete -c git-tmp -n '__fish_git_tmp_at command' -a rm -d 'Remove paths'
complete -c git-tmp -n '__fish_git_tmp_at rm' -l force -d 'Remove pinned paths'
complete -c git-tmp -n '__fish_git_tmp_at command' -a prune -d 'Remove old unpinned entries'
complete -c git-tmp -n '__fish_git_tmp_at prune' -l older -x -d 'Set the minimum age'
complete -c git-tmp -n '__fish_git_tmp_at prune' -o n -d 'Show what prune would remove'

function __fish_git_tmp_needs_path
    set -l words (commandline -opc)
    switch "$words[2]"
        case rm
            return 0
        case path pin unpin
            for word in $words[3..]
                if test "$word" != --
                    return 1
                end
            end
            return 0
    end
    return 1
end
function __fish_git_tmp_paths
    set -l prefix (string unescape -- (commandline -ct) | string collect)
    git-tmp --complete "$prefix" 2>/dev/null
end
complete -c git-tmp -n '__fish_git_tmp_needs_path' -a '(__fish_git_tmp_paths)'

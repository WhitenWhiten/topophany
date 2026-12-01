package app

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

const completionCommands = "address alerts auth backup capacity compare completion diagnose doctor edit export help history import init install local login management monitor once preferences preview problems profiles recovery renew rollout runtime serve sessions setup show sources status sync templates token validate version views windows-service worker --help --json --json-errors --source --profile --credentials"

var completionSubcommands = map[string]string{
	"local": "add list inspect save remove status", "sources": "list inspect save remove export", "alerts": "status test quiet resume", "auth": "add list revoke",
	"profiles": "list use show remove", "monitor": "configure run show path preview export list remove metrics stream", "views": "list save open remove",
	"management":         "init credential keys enroll inspect enable disable constraints revert-local serve nodes config deployment update release helper",
	"management release": "keygen manifest verify-local mirror-receipt verify sign catalog refresh-catalog rotate-root",
	"management config":  "plan publish", "management deployment": "quiesce activate cancel", "management update": "publish activate cancel",
	"show": "overview topology servers services paths checks incidents observers map products", "preferences": "show set reset", "completion": "bash zsh fish powershell",
}

func (a *App) completion(args []string) error {
	if len(args) > 0 && args[0] == "_list" {
		candidates := completionCommands
		if words := args[1:]; len(words) > 0 {
			candidates = completionSubcommands[strings.Join(words, " ")]
			if words[len(words)-1] == "--source" {
				candidates = "client direct local"
			}
		}
		for _, candidate := range strings.Fields(candidates) {
			fmt.Fprintln(a.Out, candidate)
		}
		return nil
	}
	if len(args) != 1 {
		return errors.New("usage: topo completion bash|zsh|fish|powershell")
	}
	script := completionScripts[args[0]]
	if script == "" {
		return errors.New("choose bash, zsh, fish or powershell")
	}
	_, err := io.WriteString(a.Out, script)
	return err
}

var completionScripts = map[string]string{
	"bash": `_topo_complete() {
    local word candidate
    word="${COMP_WORDS[COMP_CWORD]}"
    COMPREPLY=()
    while IFS= read -r candidate; do
        if [[ "$candidate" == "$word"* ]]; then COMPREPLY+=("$candidate"); fi
    done < <(command topo completion _list "${COMP_WORDS[@]:1:COMP_CWORD-1}")
}
complete -o default -F _topo_complete topo
`,
	"zsh": `#compdef topo
_topo() {
    local -a candidates
    candidates=("${(@f)$(command topo completion _list "${words[@]:1:CURRENT-2}")}")
    compadd -- "${candidates[@]}"
}
compdef _topo topo
`,
	"fish": `function __topo_candidates
    set -l words (commandline -opc)
    command topo completion _list $words[2..-1]
end
complete -c topo -a '(__topo_candidates)'
`,
	"powershell": `Register-ArgumentCompleter -Native -CommandName topo -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $words = @($commandAst.CommandElements | Select-Object -Skip 1 | Where-Object { $_.Extent.EndOffset -le ($cursorPosition - $wordToComplete.Length) } | ForEach-Object { $_.Extent.Text })
    & topo completion _list @words | Where-Object { $_.StartsWith($wordToComplete) } | ForEach-Object {
        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
}
`,
}

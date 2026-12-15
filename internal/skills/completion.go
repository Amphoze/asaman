package skills

import "fmt"

const bashCompletion = `_asaman() {
  local cur prev verbs="search sessions mem feedback index doctor setup serve import-csess skills completion version"
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"
  if [ "$COMP_CWORD" -eq 1 ]; then
    COMPREPLY=($(compgen -W "$verbs" -- "$cur"))
  elif [ "$prev" = "skills" ]; then
    COMPREPLY=($(compgen -W "list add upload" -- "$cur"))
  elif [ "$prev" = "completion" ]; then
    COMPREPLY=($(compgen -W "bash zsh" -- "$cur"))
  else
    COMPREPLY=($(compgen -W "--force --from --yes --dry-run --allow-secrets" -- "$cur"))
  fi
}
complete -F _asaman asaman
# eval "$(asaman completion bash)"
`

const zshCompletion = `#compdef asaman
_asaman() {
  local -a verbs flags
  verbs=(search sessions mem feedback index doctor setup serve import-csess skills completion version)
  flags=(--force --from --yes --dry-run --allow-secrets)
  if (( CURRENT == 2 )); then
    compadd -a verbs
  elif [[ $words[2] == skills && CURRENT == 3 ]]; then
    compadd list add upload
  elif [[ $words[2] == completion && CURRENT == 3 ]]; then
    compadd bash zsh
  else
    compadd -a flags
  fi
}
compdef _asaman asaman
# source <(asaman completion zsh)
`

// CompletionScript returns the static completion script for bash or zsh.
func CompletionScript(shell string) (string, error) {
	switch shell {
	case "bash":
		return bashCompletion, nil
	case "zsh":
		return zshCompletion, nil
	}
	return "", fmt.Errorf("unsupported shell %q (want bash or zsh)", shell)
}

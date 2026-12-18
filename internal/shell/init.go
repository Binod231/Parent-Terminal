package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// InitScript returns the shell integration script for bash, zsh, or powershell.
func InitScript(shellName, binPath string) (string, error) {
	if binPath == "" {
		if exe, err := os.Executable(); err == nil {
			binPath = exe
		} else {
			binPath = "parent-terminal"
		}
	}

	switch strings.ToLower(strings.TrimSpace(shellName)) {
	case "bash":
		return bashScript(binPath), nil
	case "zsh":
		return zshScript(binPath), nil
	case "powershell", "pwsh":
		return powershellScript(binPath), nil
	default:
		return "", fmt.Errorf("unsupported shell %q (supported: bash, zsh, powershell)", shellName)
	}
}

// InstallHook appends the shell integration line to the user's shell rc file.
func InstallHook(shellName string) (string, error) {
	if shellName == "" {
		shellName = detectShell()
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	var rcPath, hookLine string
	switch strings.ToLower(shellName) {
	case "bash":
		rcPath = filepath.Join(home, ".bashrc")
		hookLine = `eval "$(parent-terminal init bash)"`
	case "zsh":
		rcPath = filepath.Join(home, ".zshrc")
		hookLine = `eval "$(parent-terminal init zsh)"`
	case "powershell", "pwsh":
		if runtime.GOOS == "windows" {
			rcPath = filepath.Join(home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1")
		} else {
			rcPath = filepath.Join(home, ".config", "powershell", "Microsoft.PowerShell_profile.ps1")
		}
		hookLine = `Invoke-Expression (& parent-terminal init powershell | Out-String)`
	default:
		return "", fmt.Errorf("unsupported shell %q", shellName)
	}

	if err := os.MkdirAll(filepath.Dir(rcPath), 0o755); err != nil {
		return "", err
	}

	existing, _ := os.ReadFile(rcPath)
	if strings.Contains(string(existing), "parent-terminal init") {
		return rcPath, nil
	}

	f, err := os.OpenFile(rcPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close()

	if _, err := fmt.Fprintf(f, "\n# Parent-Terminal shell integration\n%s\n", hookLine); err != nil {
		return "", err
	}
	return rcPath, nil
}

func detectShell() string {
	if runtime.GOOS == "windows" {
		return "powershell"
	}
	sh := filepath.Base(os.Getenv("SHELL"))
	if sh == "zsh" {
		return "zsh"
	}
	return "bash"
}

func bashScript(binPath string) string {
	return fmt.Sprintf(`# Parent-Terminal Bash Integration
export PT_BIN=%q
export PT_TARGET="${PT_TARGET:-all}"

pt() {
  local cmd="${1:-}"
  case "$cmd" in
    unlock)
      local out
      out="$("$PT_BIN" unlock --shell=posix)" || return $?
      eval "$out"
      export PT_TARGET="${PT_TARGET:-all}"
      ;;
    lock)
      unset PT_SESSION_KEY PT_BROADCAST
      echo "Parent-Terminal locked."
      ;;
    cd)
      export PT_TARGET="${2:-all}"
      echo "Target scope set to '$PT_TARGET'."
      ;;
    broadcast)
      case "${2:-}" in
        on|1|true)
          export PT_BROADCAST=1
          shopt -s extdebug
          echo "Broadcast mode ON (commands run on '$PT_TARGET'). Type 'pt broadcast off' to return to local shell."
          ;;
        off|0|false)
          unset PT_BROADCAST
          shopt -u extdebug
          echo "Broadcast mode OFF (normal local terminal)."
          ;;
        *)
          echo "Broadcast is: ${PT_BROADCAST:+ON}${PT_BROADCAST:-OFF}"
          ;;
      esac
      ;;
    *)
      "$PT_BIN" "$@"
      ;;
  esac
}

su() {
  if [ "$#" -eq 1 ] && [ "${1#-}" = "$1" ] && [ -n "${PT_SESSION_KEY:-}" ]; then
    if "$PT_BIN" has "$1" >/dev/null 2>&1; then
      "$PT_BIN" su "$1"
      return $?
    fi
  fi
  command su "$@"
}

_pt_broadcast_trap() {
  [ -z "${PT_BROADCAST:-}" ] && return 0
  [ -n "${_PT_IN_PROMPT:-}" ] && return 0
  case "$BASH_COMMAND" in
    pt|pt\ *|su|su\ *|exit|clear|_pt_*)
      return 0
      ;;
  esac
  "$PT_BIN" run "$BASH_COMMAND"
  return 1
}

trap '_pt_broadcast_trap' DEBUG
if [[ "${PROMPT_COMMAND:-}" != *"_PT_IN_PROMPT"* ]]; then
  PROMPT_COMMAND="_PT_IN_PROMPT=1; ${PROMPT_COMMAND:+$PROMPT_COMMAND; }_PT_IN_PROMPT="
fi

_pt_su_complete() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  [ "$COMP_CWORD" -eq 1 ] || return 0
  [ -n "${PT_SESSION_KEY:-}" ] || return 0
  local servers
  servers="$("$PT_BIN" names 2>/dev/null)"
  COMPREPLY=( $(compgen -W "$servers" -- "$cur") )
}

_pt_complete() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local sub="${COMP_WORDS[1]:-}"
  if [ "$COMP_CWORD" -eq 1 ]; then
    COMPREPLY=( $(compgen -W "unlock lock ls add rm remove import import-ssh su cd ping run install schedule broadcast" -- "$cur") )
    return 0
  fi
  case "$sub" in
    su|use|ssh|rm|remove)
      if [ "$COMP_CWORD" -eq 2 ] && [ -n "${PT_SESSION_KEY:-}" ]; then
        local servers
        servers="$("$PT_BIN" names 2>/dev/null)"
        COMPREPLY=( $(compgen -W "$servers" -- "$cur") )
      fi
      ;;
    cd|ls)
      if [ "$COMP_CWORD" -eq 2 ] && [ -n "${PT_SESSION_KEY:-}" ]; then
        local groups servers
        groups="$("$PT_BIN" groups 2>/dev/null)"
        servers="$("$PT_BIN" names 2>/dev/null)"
        COMPREPLY=( $(compgen -W "all $groups $servers" -- "$cur") )
      fi
      ;;
    broadcast)
      if [ "$COMP_CWORD" -eq 2 ]; then
        COMPREPLY=( $(compgen -W "on off" -- "$cur") )
      fi
      ;;
    import|import-ssh)
      if [ "$COMP_CWORD" -eq 2 ]; then
        COMPREPLY=( $(compgen -f -- "$cur") )
      fi
      ;;
  esac
}

complete -F _pt_su_complete su
complete -F _pt_complete pt
`, binPath)
}

func zshScript(binPath string) string {
	return fmt.Sprintf(`# Parent-Terminal Zsh Integration
export PT_BIN=%q
export PT_TARGET="${PT_TARGET:-all}"

pt() {
  local cmd="${1:-}"
  case "$cmd" in
    unlock)
      local out
      out="$("$PT_BIN" unlock --shell=posix)" || return $?
      eval "$out"
      export PT_TARGET="${PT_TARGET:-all}"
      ;;
    lock)
      unset PT_SESSION_KEY PT_BROADCAST
      echo "Parent-Terminal locked."
      ;;
    cd)
      export PT_TARGET="${2:-all}"
      echo "Target scope set to '$PT_TARGET'."
      ;;
    broadcast)
      case "${2:-}" in
        on|1|true)
          export PT_BROADCAST=1
          echo "Broadcast mode ON (commands run on '$PT_TARGET'). Type 'pt broadcast off' to return to local shell."
          ;;
        off|0|false)
          unset PT_BROADCAST
          echo "Broadcast mode OFF (normal local terminal)."
          ;;
        *)
          echo "Broadcast is: ${PT_BROADCAST:+ON}${PT_BROADCAST:-OFF}"
          ;;
      esac
      ;;
    *)
      "$PT_BIN" "$@"
      ;;
  esac
}

su() {
  if [ "$#" -eq 1 ] && [ "${1#-}" = "$1" ] && [ -n "${PT_SESSION_KEY:-}" ]; then
    if "$PT_BIN" has "$1" >/dev/null 2>&1; then
      "$PT_BIN" su "$1"
      return $?
    fi
  fi
  command su "$@"
}

_pt_su_complete() {
  [ -n "${PT_SESSION_KEY:-}" ] || return 0
  local -a servers
  servers=(${(f)"$("$PT_BIN" names 2>/dev/null)"})
  compadd -a servers
}

_pt_complete() {
  local -a subcmds servers groups
  if (( CURRENT == 2 )); then
    subcmds=(unlock lock ls add rm remove import import-ssh su cd ping run install schedule broadcast)
    compadd -a subcmds
    return 0
  fi
  case "${words[2]}" in
    su|use|ssh|rm|remove)
      if (( CURRENT == 3 )) && [ -n "${PT_SESSION_KEY:-}" ]; then
        servers=(${(f)"$("$PT_BIN" names 2>/dev/null)"})
        compadd -a servers
      fi
      ;;
    cd|ls)
      if (( CURRENT == 3 )) && [ -n "${PT_SESSION_KEY:-}" ]; then
        groups=(all ${(f)"$("$PT_BIN" groups 2>/dev/null)"})
        servers=(${(f)"$("$PT_BIN" names 2>/dev/null)"})
        compadd -a groups servers
      fi
      ;;
    broadcast)
      if (( CURRENT == 3 )); then
        compadd on off
      fi
      ;;
    import|import-ssh)
      if (( CURRENT == 3 )); then
        _files
      fi
      ;;
  esac
}

if command -v compdef >/dev/null 2>&1; then
  compdef _pt_su_complete su
  compdef _pt_complete pt
fi
`, binPath)
}

func powershellScript(binPath string) string {
	return fmt.Sprintf(`# Parent-Terminal PowerShell Integration
$env:PT_BIN = %q
if (-not $env:PT_TARGET) { $env:PT_TARGET = "all" }

function pt {
  param([Parameter(ValueFromRemainingArguments=$true)][string[]]$ArgsList)
  if (-not $ArgsList -or $ArgsList.Count -eq 0) {
    & $env:PT_BIN
    return
  }
  $cmd = $ArgsList[0]
  switch ($cmd) {
    "unlock" {
      $out = & $env:PT_BIN unlock --shell=powershell
      if ($LASTEXITCODE -eq 0) {
        Invoke-Expression ($out -join "` + "`n" + `")
        if (-not $env:PT_TARGET) { $env:PT_TARGET = "all" }
      }
    }
    "lock" {
      Remove-Item Env:PT_SESSION_KEY -ErrorAction SilentlyContinue
      Write-Host "Parent-Terminal locked."
    }
    "cd" {
      $env:PT_TARGET = if ($ArgsList.Count -gt 1) { $ArgsList[1] } else { "all" }
      Write-Host "Target scope set to '$($env:PT_TARGET)'."
    }
    default {
      & $env:PT_BIN @ArgsList
    }
  }
}

function su {
  param([Parameter(ValueFromRemainingArguments=$true)][string[]]$ArgsList)
  if ($ArgsList.Count -eq 1 -and -not $ArgsList[0].StartsWith("-") -and $env:PT_SESSION_KEY) {
    & $env:PT_BIN has $ArgsList[0] *> $null
    if ($LASTEXITCODE -eq 0) {
      & $env:PT_BIN su $ArgsList[0]
      return
    }
  }
  Write-Host "Server '$($ArgsList[0])' not in unlocked vault."
}

Register-ArgumentCompleter -CommandName su -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  if (-not $env:PT_SESSION_KEY) { return }
  & $env:PT_BIN names 2>$null | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
    [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
  }
}

Register-ArgumentCompleter -CommandName pt -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  $tokens = $commandAst.CommandElements
  $sub = if ($tokens.Count -ge 2) { $tokens[1].Extent.Text } else { "" }
  if ($tokens.Count -le 2 -and $wordToComplete -eq $sub) {
    @("unlock","lock","ls","add","rm","remove","import","import-ssh","su","cd","ping","run","install","schedule","broadcast") |
      Where-Object { $_ -like "$wordToComplete*" } |
      ForEach-Object { [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_) }
    return
  }
  if ($sub -in @("su","use","ssh","rm","remove") -and $env:PT_SESSION_KEY) {
    & $env:PT_BIN names 2>$null | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
      [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
  } elseif ($sub -in @("cd","ls") -and $env:PT_SESSION_KEY) {
    @("all") + (& $env:PT_BIN groups 2>$null) + (& $env:PT_BIN names 2>$null) |
      Where-Object { $_ -like "$wordToComplete*" } |
      ForEach-Object { [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_) }
  } elseif ($sub -eq "broadcast") {
    @("on","off") | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
      [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
  } elseif ($sub -in @("import","import-ssh")) {
    Get-ChildItem -Name "$wordToComplete*" 2>$null | ForEach-Object {
      [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
  }
}
`, binPath)
}

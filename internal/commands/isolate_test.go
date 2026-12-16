package commands

import "github.com/simdevWarden/repowarden/internal/testenv"

// Tests isolés du dépôt où ils tournent (hook pre-push dans un worktree) : voir internal/testenv.
func init() { testenv.Isolate() }

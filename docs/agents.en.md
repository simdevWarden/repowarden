# AI agents

An AI agent (Claude Code, opencode…) can change a protected branch, work without a ticket or bypass the hooks. Git hooks stop it only at commit time and CI only at the PR: the work done until then is lost. The **guard** stops it **before each action**, with the repowarden command to run instead.

```bash
repowarden agents init        # Claude Code and opencode, in the repository (to commit)
git add .claude/settings.json .claude/skills/repowarden/SKILL.md .opencode/plugins/repowarden-garde.js .opencode/plugins/repowarden-garde-v2.js .opencode/skills/repowarden/SKILL.md
```

## What is refused

Only in a repowarden repository (`.repowarden.conf`, a `repowarden.*` setting or active repowarden hooks); anywhere else, everything is allowed. Same settings as the hooks.

| Agent action | Refused when | Instead |
|---|---|---|
| Change a file | detached HEAD; protected branch (`protectedBranches`, `integrationBranch`); if the repository tracks its [tickets](tickets.md): branch that is not a ticket's branch (`type/<n>-topic`). Never for a file ignored by git and not tracked (`git check-ignore`): it is never versioned | `repowarden ticket <n>` (without ticket tracking: `git switch -c <type>/<topic>`) |
| Change a tool verification setting (`.github/actionlint.yaml`/`.yml`, `.shellcheckrc`, `.markdownlint*`, `.yamllint*`, `.gitleaks.toml`, `.gitleaksignore`, `.pre-commit-config.yaml`, `.repowarden.conf`), by editing the file or through a shell redirection (`>`, `>>`, `2>`, `&>`; editing tools, redirections and usual file commands, not a script run by an interpreter) | always, anywhere in the repository, unless `repowarden.agentsConfig = true`: setting a tool is the maintainer's decision | fix the code rather than the rule; only the maintainer sets the tool |
| Write or commit a protected path (`agentsProtectedPaths`, see [configuration](configuration.en.md)), by editing, shell redirection or usual file command, or by `repowarden cc` / `git commit` whose index, `-a` or given paths touch it | always when the setting names the path (read in the tree and in `HEAD`), even with `agentsConfig = true`: the maintainer's decision | ask the maintainer |
| Create a branch (`git checkout -b`, `git switch -c`, `git branch <name>`, `git worktree add -b`) | the repository tracks its tickets | `repowarden ticket <n>`: branches come from tickets |
| `git commit` | always, except `--amend --no-edit` | `repowarden cc -m "…" --refs "Ticket : #<n>"` (or `git cc`) |
| `repowarden cc`, `git cc` | protected branch: the commit would be refused there, and without a terminal `cc` does not create a branch for the agent | `git switch -c <type>/<topic>` (changes follow); if the repository tracks its tickets: `repowarden ticket <n>` |
| any commit (`git commit --amend --no-edit` included) | repowarden hooks inactive in the repository (no `core.hooksPath` to the repowarden hooks): messages, secrets and formatting would not be checked | `repowarden install` (or `--global`) |
| `--no-verify` (and `git commit -n`) | always | run it again without, fix what the hooks report |
| `git add .`, `-A`, `--all` | always | `git add <files>` |
| command whose path contains a space (`"/opt/my folder/git" commit …`), a Windows extension (`git.exe`, `repowarden.cmd`) or an unclosed quote | recognised on the last path element (`/` or `\`, without `.exe`/`.cmd`/`.bat`) and refused like its short form; an unclosed quote is an unreadable command, refused (when in doubt, refuse) | fix the quotes and run the short command |
| forced `git push`: `--force`, `-f` (`-uf`…), `--force-with-lease[=…]`, `--force-if-includes`, `+branch` refspec | always: it rewrites the history already pushed | fix it with a new commit (`repowarden cc …`), then `git push` without forcing |
| `gh issue create` | always | `repowarden ticket new "<title>"` |
| `repowarden ticket new` | always, unless `repowarden.agentsTickets = true`: creating a ticket is the maintainer's decision (`--help` stays allowed) | report the defect to the maintainer, who creates the ticket; or note it on the current ticket |
| **workdir** (opencode format) | the `workdir` argument, if present and non-empty, becomes the command's working directory (absolute as-is, relative resolved from `cwd`); non-existent directory: closest existing directory (`dossier_r`) | `repowarden ticket <n>` (without ticket tracking: `git switch -c <type>/<topic>`) |
| `gh issue comment`, `gh issue edit` | always | `repowarden ticket comment <n> "…"`, `repowarden ticket label <n> <label>` |
| `gh pr create` | always: the draft PR is opened by the bot on the first push | `git push -u origin HEAD` |
| `gh run rerun` | always | `repowarden run rerun <id>` |
| `gh pr ready`, `gh pr merge`, `gh pr review --approve`, writing `gh api …/pending_deployments` | always, even with a ticket: the maintainer's decision | say the PR is ready, the maintainer decides |
| writing `gh api` on a ticket's decision labels: `POST`/`DELETE`/`PUT` on `…/issues/<n>/labels[/<name>]`, `PATCH …/issues/<n>` with `labels`, `--input` | always, even with `REPOWARDEN_TICKET=<n>`: setting, removing or replacing `validé`, a status or `à décider` is the maintainer's decision; a write that replaces or empties the set is refused when in doubt, and other labels stay subject to a validated ticket | ask the maintainer to change the label |
| `repowarden ticket label <n> validé` (and `--remove`), any status label (`statut: …`) or `à décider` | always, even with `REPOWARDEN_TICKET=<n>`: validating a ticket is the maintainer's decision | ask the maintainer to validate the ticket, then `repowarden ticket <n>`; other labels (`type: fix`…) stay allowed |
| any other `gh` command (refused by default): writing `gh api` (`-X` other than `GET`, `-f`/`-F`/`--input` without `-X GET`, `graphql` mutation), `gh repo edit`, `gh issue close`, `gh pr comment`, `gh pr review` without `--approve`, `gh release create`, `gh label create`, `gh gist`, unknown subcommand… | without a `REPOWARDEN_TICKET=<n>` prefix of an **open and validated** ticket (read with `gh issue view <n>`, in the current repository or the `-R` one); unreadable ticket: refused (a write without proof of a ticket) | create the ticket (`repowarden ticket new`), get it validated, then `REPOWARDEN_TICKET=<n> gh …` |

Only known `gh` reads are allowed without a ticket: `view`, `list`, `status`, `checks`, `diff`, `watch`, `gh search`, `gh browse`, read-only `gh api`, `gh auth status`, help (`--help`), plus `gh pr edit` (PR description). **Anything that is not a read is refused without a ticket**, forgotten or future subcommands included. Every change, GitHub settings included, starts from a ticket created beforehand.

Help and preview (`--help`, `-h`, `--dry-run` of `repowarden cc`, `git cc`, `git commit`) are always allowed: nothing is committed. Each command of a shell line is checked (`&&`, `;`, `|`…), in the right repository (`cd`, `git -C`). A refusal applies to **the whole line**: none of it runs, not even the other commands (`git add a.txt && git commit …` adds nothing), and the message says so. A refusal gives the reason and the command:

```text
✖ repowarden : change refused: "main" is a protected branch.
  → Work on a ticket's branch: repowarden ticket <n>
```

## Supported tools

| Tool | Wiring | Project (`--projet`, default) | User (`--global`) |
|---|---|---|---|
| [Claude Code](https://code.claude.com/docs/en/hooks) | `PreToolUse` hook (`Edit`, `Write`, `MultiEdit`, `NotebookEdit`, `Bash` tools): `repowarden guard --format claude` | `.claude/settings.json` | `$CLAUDE_CONFIG_DIR/settings.json` ([if set](https://code.claude.com/docs/en/settings)), else `~/.claude/settings.json` |
| [opencode](https://opencode.ai/docs/plugins/) 1.x | plugin, `tool.execute.before` hook (`edit`, `write`, `apply_patch`, `bash` tools) | `.opencode/plugins/repowarden-garde.js` | `$OPENCODE_CONFIG_DIR/plugins/` ([if set](https://opencode.ai/docs/config/)), else `${XDG_CONFIG_HOME:-~/.config}/opencode/plugins/` |
| opencode 2.x (`@opencode/cli`) | `{ id, setup }` plugin, `ctx.tool.hook("execute.before")` hook (`edit`, `write`, `shell` tools) | `.opencode/plugins/repowarden-garde-v2.js` | same folder |

Two files, one per opencode version: opencode 1.x takes a module with a default `{ id, setup }` export for a 2.x plugin and no longer calls its 1.x export. Each version loads both; the other version's file does nothing. Tried with opencode 1.18.34, 1.19.4 and 2.1.4.

`repowarden agents init --claude` or `--opencode` for a single tool. Re-runnable: an existing `settings.json` is completed (nothing if the hook is already there), a modified plugin is kept as is and reported. **The guard follows repowarden updates**: a plugin written by repowarden (first line `// Garde-fou repowarden pour opencode…`, the former standalone plugin included) or a `repowarden guard…` hook in a form other than the current one is replaced by the template, other hooks staying intact ("guard updated"). A personal file (without that header) is never overwritten. `repowarden statut` reports an outdated guard, in the repository or for the user, with `repowarden agents init` (`--global` for the user); `repowarden install` updates, without asking, the user guard already wired. repowarden hooks inactive (repository, or `--global` without `repowarden install --global`): reported, with the command, since the guard will then refuse commits. `repowarden statut` and `repowarden install` report an agent present (`claude` or `opencode` in the `PATH`, or their configuration folder) with the guard wired neither in the repository nor for the user, with `repowarden agents init`; `install` offers it in a terminal.

### Removing the guard

```bash
repowarden agents remove             # repository; --global: user configuration (alias: remove)
```

Same options as `init` (`--claude`, `--opencode`, `--projet`, `--global`). Only what `init` wrote goes: in `settings.json`, the `repowarden guard` commands (other hooks and settings stay; the file is deleted if nothing is left); each opencode plugin if identical to its template (modified, it is kept and reported). Run again, nothing to remove, no error.

### Customizing the skill

If the repowarden skill placed by `repowarden agents init` still has the marker line `<!-- repowarden:skill ... -->`, it is considered placed by repowarden and will be replaced by the template on the next `agents init`. To customize it, remove that marker line from `SKILL.md` (Claude Code or opencode, project or global). A skill without the marker is kept as is by `agents init` and `agents retirer`.

## Delegating a ticket to opencode

`repowarden agents delegate <n>` has opencode work on a **validated** ticket, in two steps, with no command to run by
hand and no global approval:

```bash
repowarden ticket <n>                      # ticket branch, if not done yet
repowarden agents delegate <n>             # the agent reads the ticket and presents its plan: nothing is changed
repowarden agents delegate <n> --approve   # your approval: it applies the plan, then the checks run
repowarden agents delegate <n> --approve --note "keep x.go: another PR changes it"   # approval with your remarks
repowarden agents delegate <n> --status    # state; --clean removes the isolated workspace
repowarden agents delegate <n> --model provider/model   # force a model for this delegation
```

- **Prerequisites**: open ticket, `validé` label, a « Conception retenue » comment from a maintainer, ticket branch on
  `origin`. The agent's mission (`MISSION.md`) is built from the ticket and that design; it lists the allowed commands
  and reminds that a refusal only concerns the refused command.
- **Isolated workspace**: a Git worktree in `.git/repowarden/delegations/<n>/work`, on the ticket branch. Your working
  tree is untouched; the plan, session, log and checks are kept next to it.
- **Bounded agent**: versioned template `hooks/agents/opencode-delegate.md`. Everything is denied except reading,
  editing inside the isolated workspace, read-only Git commands, harmless read commands (`ls`, `cat`, `cd`, `pwd`,
  `echo`, `sed -n` but not `sed -n -i`, …), `git rm <path>` / `git rm -r <path>` and the project's
  commands (`delegateCommands` in `.repowarden.conf`); `git commit`, `git push`, branch changes, `gh`, `rm -rf` and
  `git rm --cached` always stay denied.
- **System sandbox** (`delegateSandbox`, #635): the agent runs isolated, under `sandbox-exec` (macOS) or `bwrap`
  (Linux). It reads none of the workstation credentials (`~/.ssh`, `~/.gnupg`, `~/.aws`, `~/.kube`, `~/.docker`,
  `~/.config/gh`, `~/.netrc`, macOS keychain...) and writes only to its delegation space, the temporary folders and
  the tool caches (opencode, Go, npm); the repository's Git hooks and config stay read-only. The network is not
  filtered (the model is remote): a ticket's text can still push the agent to send what it reads in the repository.
  `auto` (default) isolates when the tool exists and warns otherwise (Windows, `bwrap` missing or user namespaces
  forbidden); `required` refuses to start the agent without isolation; `off` removes it.
- **Approval**: without `--approve`, nothing is changed. `--note "<remarks>"` (with `--approve` only) sends your
  review remarks on the plan with the approval; they take precedence over the plan presented, so a small correction
  does not mean starting over. The checks (`delegateVerify`) are run by repowarden, not by
  the agent, and their output is kept. After the second step, repowarden shows the summary of `shell` calls in the log
  (succeeded/refused) and warns for every `delegateCommands` pattern never run.
- **Afterwards**: review (`git -C .git/repowarden/delegations/<n>/work diff`), then `repowarden cc` in the isolated
  workspace, push and PR, as for work done by hand.
- **Models**: `delegateModels` (`.repowarden.conf`) is an ordered list of opencode models in `provider/model` format,
  separated by commas (for instance the models from `~/.config/opencode/opencode.jsonc`). Each new delegation takes the
  next model in round-robin order: the index of the last model used is kept in
  `.git/repowarden/delegations/rotation`, shared by all delegations of the repository (missing or corrupt index: start
  again from the beginning). The chosen model is written to `.git/repowarden/delegations/<n>/model` and **reused as is
  by `--approve`** (same session): `--status` shows it. `--model provider/model` forces a model for one delegation,
  outside the round-robin. Empty or absent list: no `--model` is passed, behaviour unchanged.
- **Model failure** (first step only): non-zero code, or no session in the output. The next model is tried, at most once
  per model; every attempt is recorded in `journal.log` with its model and code, and the first step shows the used
  model and the discarded ones. If all fail, an error with the log. At the second step (`--approve`), no model change:
  the failure is returned as is, with the log.

## Checker: `repowarden guard`

One checker for all tools: it reads the action on standard input (JSON) and answers with its exit code.

| Code | Meaning | Effect |
|---|---|---|
| 0 | allowed | the action runs |
| 2 | refused | Claude Code blocks the call and passes the message to the agent; the opencode plugin throws an error with this message |
| other | guard out of order (jq missing, unreadable JSON) | nothing is blocked: a warning only |

Formats: `--format claude` (`tool_name`, `tool_input`, `cwd`: the `PreToolUse` hook input), `--format opencode` (default: `tool`, `args`, `cwd`).

## Code instructions

Every new function has, right above it, one or two lines saying what it does and **why**, without paraphrasing the code: features documented in the code, without big comment blocks. Copy it into the project instructions (`AGENTS.md`, `CLAUDE.md`…); the pre-commit hook and the CI report omissions ([functions without a comment](hooks.md#functions-without-a-comment)).

## Project map

**Before changing a file X: `repowarden carte X`.** The agent reads the useful excerpt instead of exploring the repository: X's functions and their why, the tests covering it (to write first, then run again, with the command), the tickets that changed it and their design ([project map](carte.md)). `repowarden carte <function>` and `repowarden carte '#<n>'` too. Copy it into the project instructions (`AGENTS.md`, `CLAUDE.md`…). A modification refused by the guard reminds it:

```text
✖ repowarden: change refused: "main" is a protected branch.
  → Work on a ticket's branch: repowarden ticket <n>
  → Before changing bin/guard, once on the right branch: repowarden carte bin/guard (functions, tests, tickets)
```

## Limitations

- **Safety net, not a wall**: git hooks and the `ticket` check in CI remain the protection. A change made through the shell (`sed -i`, `>` redirection, script) is not seen before the commit, where the hooks check it.
- **Protected paths: the reliable guard is at commit.** The tool hook only sees paths written in the action (editing, redirection, usual file commands); a script, an obscure `sed -i` or a generator changes them unseen. The **pre-commit** therefore refuses any agent commit whose index touches an `agentsProtectedPaths` pattern. It recognises the agent from the commit's environment: `CLAUDECODE` (set by Claude Code), `OPENCODE` (set by opencode, inherited by its shell commands) or `REPOWARDEN_AGENT=1` (explicit: export it from any other agent launcher, `devzone agent` and `claude -p` included). A human in a terminal, without these variables, commits as before.
- **GitHub writes**: only `gh` ones are seen, and only from a repowarden repository: `gh -R …` run outside such a repository is not seen; neither are the web interface and `curl` to the API.
- **Reading a shell line**: simple splitting (quotes and subshells are not interpreted); a command hidden in `bash -c "…"` or in a variable is not seen.
- **Requirements**: `repowarden` on the `PATH` (`npm install -g repowarden`) and [jq](https://jqlang.org). Otherwise nothing is blocked (the guard never blocks an agent because of a failure).
- **opencode**: the plugin API is evolving. In 1.x, the documented `tool.execute.before` hook; in 2.x, `ctx.tool.hook("execute.before")`, established by testing (not documented yet). A repowarden plugin written before the 2.x plugin is reported outdated by `repowarden statut` and completed by `repowarden agents init`.
- **Other tools** (Cursor, Gemini CLI…): not supported yet; only hooks and CI apply.

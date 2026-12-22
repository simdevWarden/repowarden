package i18n

// goMessages : messages des commandes écrites directement en Go (aucune version bash), en français (langue de
// référence) et en anglais. Pourquoi : plus aucun texte nouveau dans les catalogues .sh, gardés seulement tant que des
// scripts bash les lisent ; une clé de ce fichier ne doit pas exister dans fr.sh (test de cohérence).
var goMessages = map[string]map[string]string{
	"fr": {
		"help.agents_delegate": "        repowarden agents delegate <n> [--approve | --status | --clean]\n" +
			"  delegate : fait travailler opencode sur le ticket validé <n> (plan, puis --approve), espace isolé, sans\n" +
			"  commit ni push (repowarden agents delegate --help).",
		"help.delegate": "Usage : repowarden agents delegate <n> [--approve | --status | --clean [--force]] [--model <fournisseur/modèle>]\n\n" +
			"Fait travailler opencode sur le ticket validé <n>, en deux temps, dans un espace isolé :\n" +
			"  repowarden agents delegate <n>            l'agent lit le ticket et présente son plan (rien n'est modifié)\n" +
			"  repowarden agents delegate <n> --approve  ta validation du plan : l'agent l'applique, puis les\n" +
			"                                            vérifications du projet (delegateVerify) sont lancées\n" +
			"  --note \"<remarques>\"                      avec --approve : tes remarques sur le plan, transmises avec\n" +
			"                                            la validation (elles priment sur le plan présenté)\n" +
			"  repowarden agents delegate <n> --status   état de la délégation\n" +
			"  repowarden agents delegate <n> --clean    retire l'espace isolé (--force : même non poussé)\n" +
			"  --model <fournisseur/modèle>              impose le modèle opencode (sinon tourniquet delegateModels)\n\n" +
			"Réglages (.repowarden.conf) : delegateCommands (commandes permises à l'agent, motifs séparés par des\n" +
			"virgules, ex. go *,gofmt *), delegateVerify (vérifications lancées après l'exécution),\n" +
			"delegateModels (modèles opencode en tourniquet, ex. fournisseur/modele,... ; vide = modèle par défaut).\n" +
			"Jamais de commit ni de push par l'agent : relis, puis repowarden cc dans l'espace isolé.",
		"delegate.no_opencode":          "opencode introuvable : https://opencode.ai (ou REPOWARDEN_OPENCODE)",
		"delegate.bad_number":           "Numéro de ticket attendu : repowarden agents delegate <n>",
		"delegate.ticket_closed":        "Ticket #%s fermé : rien à déléguer.",
		"delegate.not_validated":        "Ticket #%s sans le label « validé » : un mainteneur le valide d'abord.",
		"delegate.no_design":            "Ticket #%s sans commentaire « Conception retenue » d'un mainteneur : la conception d'abord.",
		"delegate.no_branch":            "Branche du ticket #%s introuvable sur origin : repowarden ticket %s d'abord.",
		"delegate.workspace":            "Espace isolé : %s (branche %s)",
		"delegate.planning":             "opencode lit le ticket #%s et prépare son plan (rien n'est modifié)...",
		"delegate.plan_ready":           "Plan enregistré : %s",
		"delegate.plan_next":            "Relis le plan, puis valide-le : repowarden agents delegate %s --approve",
		"delegate.already_planned":      "Plan déjà présenté pour le ticket #%s (%s) : --approve pour le valider, --clean pour recommencer.",
		"delegate.no_plan":              "Aucun plan pour le ticket #%s : repowarden agents delegate %s d'abord.",
		"delegate.already_done":         "Le plan du ticket #%s a déjà été appliqué : --status, ou --clean pour recommencer.",
		"delegate.agent_failed":         "opencode a échoué (code %s) : journal %s",
		"delegate.no_session":           "Session opencode introuvable dans la sortie : journal %s",
		"delegate.applying":             "Validation transmise : opencode applique le plan du ticket #%s...",
		"delegate.verifying":            "Vérifications du projet : %s",
		"delegate.no_verify":            "Aucune vérification configurée (delegateVerify dans .repowarden.conf) : lance-les toi-même.",
		"delegate.verify_ok":            "Vérifications vertes : %s",
		"delegate.verify_failed":        "Vérifications en échec (code %s) : %s",
		"delegate.changed":              "Fichiers modifiés dans l'espace isolé :",
		"delegate.report":               "Compte rendu de l'agent : %s",
		"delegate.no_report":            "L'agent n'a pas écrit de compte rendu (%s).",
		"delegate.review_next":          "Relis les changements (git -C %s diff), puis commite avec repowarden cc dans l'espace isolé.",
		"delegate.status_none":          "Aucune délégation pour le ticket #%s.",
		"delegate.status":               "Ticket #%s : modèle %s, plan %s, exécution %s, vérifications %s.",
		"delegate.state_yes":            "oui",
		"delegate.state_no":             "non",
		"delegate.state_unknown":        "non lancées",
		"delegate.clean_dirty":          "Espace isolé du ticket #%s non commité ou non poussé : --clean --force pour le retirer quand même.",
		"delegate.cleaned":              "Délégation du ticket #%s retirée.",
		"delegate.unsafe_command":       "delegateCommands : « %s » refusé (joker seul ou lanceur générique : exécution arbitraire).",
		"delegate.model_used":           "Modèle : %s",
		"delegate.model_skipped":        "Modèle %s écarté (code %s), essai avec %s.",
		"delegate.all_models_failed":    "Aucun modèle n'a abouti : journal %s",
		"delegate.bad_model":            "Modèle attendu après --model (format fournisseur/modèle).",
		"delegate.bad_note":             "Texte attendu après --note (tes remarques sur le plan).",
		"delegate.bad_sandbox":          "delegateSandbox inconnu : %s (auto, required ou off).",
		"delegate.sandbox_on":           "Agent isolé (%s) : identifiants du poste illisibles, écriture limitée à l'espace de délégation.",
		"delegate.sandbox_none":         "Aucun bac à sable disponible (sandbox-exec sous macOS, bwrap sous Linux) : l'agent tourne sans isolation. delegateSandbox = required pour refuser.",
		"delegate.sandbox_required":     "delegateSandbox = required, mais aucun bac à sable n'est disponible (sandbox-exec sous macOS, bwrap sous Linux) : agent non lancé.",
		"delegate.note_without_approve": "--note accompagne --approve : repowarden agents delegate <n> --approve --note \"...\"",
		"delegate.bilan":                "Bilan du shell : %s commande(s) réussie(s), %s refusée(s).",
		"delegate.bilan_missing":        "Commande du projet jamais lancée : %s",
	},
	"en": {
		"help.agents_delegate": "       repowarden agents delegate <n> [--approve | --status | --clean]\n" +
			"  delegate: has opencode work on validated ticket <n> (plan, then --approve), isolated workspace, no\n" +
			"  commit or push (repowarden agents delegate --help).",
		"help.delegate": "Usage: repowarden agents delegate <n> [--approve | --status | --clean [--force]] [--model <provider/model>]\n\n" +
			"Has opencode work on validated ticket <n>, in two steps, in an isolated workspace:\n" +
			"  repowarden agents delegate <n>            the agent reads the ticket and presents its plan (nothing changed)\n" +
			"  repowarden agents delegate <n> --approve  your approval of the plan: the agent applies it, then the\n" +
			"                                            project checks (delegateVerify) run\n" +
			"  --note \"<remarks>\"                         with --approve: your remarks on the plan, sent with the\n" +
			"                                            approval (they take precedence over the plan)\n" +
			"  repowarden agents delegate <n> --status   delegation state\n" +
			"  repowarden agents delegate <n> --clean    removes the isolated workspace (--force: even unpushed)\n" +
			"  --model <provider/model>                  force the opencode model (otherwise delegateModels round-robin)\n\n" +
			"Settings (.repowarden.conf): delegateCommands (commands allowed to the agent, comma-separated patterns,\n" +
			"e.g. go *,gofmt *), delegateVerify (checks run after execution),\n" +
			"delegateModels (opencode models in round-robin, e.g. provider/model,...; empty = default model).\n" +
			"The agent never commits or pushes: review, then repowarden cc in the isolated workspace.",
		"delegate.no_opencode":          "opencode not found: https://opencode.ai (or REPOWARDEN_OPENCODE)",
		"delegate.bad_number":           "Ticket number expected: repowarden agents delegate <n>",
		"delegate.ticket_closed":        "Ticket #%s is closed: nothing to delegate.",
		"delegate.not_validated":        "Ticket #%s lacks the « validé » label: a maintainer validates it first.",
		"delegate.no_design":            "Ticket #%s has no « Conception retenue » comment from a maintainer: design first.",
		"delegate.no_branch":            "Branch of ticket #%s not found on origin: repowarden ticket %s first.",
		"delegate.workspace":            "Isolated workspace: %s (branch %s)",
		"delegate.planning":             "opencode reads ticket #%s and prepares its plan (nothing changed)...",
		"delegate.plan_ready":           "Plan saved: %s",
		"delegate.plan_next":            "Review the plan, then approve it: repowarden agents delegate %s --approve",
		"delegate.already_planned":      "Plan already presented for ticket #%s (%s): --approve to approve it, --clean to start over.",
		"delegate.no_plan":              "No plan for ticket #%s: repowarden agents delegate %s first.",
		"delegate.already_done":         "The plan of ticket #%s was already applied: --status, or --clean to start over.",
		"delegate.agent_failed":         "opencode failed (code %s): log %s",
		"delegate.no_session":           "opencode session not found in its output: log %s",
		"delegate.applying":             "Approval sent: opencode applies the plan of ticket #%s...",
		"delegate.verifying":            "Project checks: %s",
		"delegate.no_verify":            "No checks configured (delegateVerify in .repowarden.conf): run them yourself.",
		"delegate.verify_ok":            "Checks green: %s",
		"delegate.verify_failed":        "Checks failed (code %s): %s",
		"delegate.changed":              "Files changed in the isolated workspace:",
		"delegate.report":               "Agent report: %s",
		"delegate.no_report":            "The agent wrote no report (%s).",
		"delegate.review_next":          "Review the changes (git -C %s diff), then commit with repowarden cc in the isolated workspace.",
		"delegate.status_none":          "No delegation for ticket #%s.",
		"delegate.status":               "Ticket #%s: model %s, plan %s, execution %s, checks %s.",
		"delegate.state_yes":            "yes",
		"delegate.state_no":             "no",
		"delegate.state_unknown":        "not run",
		"delegate.clean_dirty":          "Isolated workspace of ticket #%s not committed or not pushed: --clean --force to remove it anyway.",
		"delegate.cleaned":              "Delegation of ticket #%s removed.",
		"delegate.unsafe_command":       "delegateCommands: « %s » refused (bare wildcard or generic runner: arbitrary execution).",
		"delegate.model_used":           "Model: %s",
		"delegate.model_skipped":        "Model %s skipped (code %s), trying %s.",
		"delegate.all_models_failed":    "No model succeeded: log %s",
		"delegate.bad_model":            "Model expected after --model (format provider/model).",
		"delegate.bad_note":             "Text expected after --note (your remarks on the plan).",
		"delegate.bad_sandbox":          "Unknown delegateSandbox: %s (auto, required or off).",
		"delegate.sandbox_on":           "Agent isolated (%s): workstation credentials unreadable, writes limited to the delegation space.",
		"delegate.sandbox_none":         "No sandbox available (sandbox-exec on macOS, bwrap on Linux): the agent runs without isolation. Set delegateSandbox = required to refuse.",
		"delegate.sandbox_required":     "delegateSandbox = required, but no sandbox is available (sandbox-exec on macOS, bwrap on Linux): agent not started.",
		"delegate.note_without_approve": "--note goes with --approve: repowarden agents delegate <n> --approve --note \"...\"",
		"delegate.bilan":                "Shell summary: %s succeeded command(s), %s refused.",
		"delegate.bilan_missing":        "Project command never run: %s",
	},
}

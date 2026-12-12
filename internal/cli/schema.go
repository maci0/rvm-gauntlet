package cli

import (
	"slices"
	"strings"
)

// clispecVersion is the clispec.dev schema version the schema command emits.
const clispecVersion = "0.3"

// schemaDoc is the capability document `sortie schema` prints (https://clispec.dev/schema/v0.3.json).
type schemaDoc struct {
	Clispec     string          `json:"clispec"`
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Description string          `json:"description"`
	Output      schemaOutput    `json:"output"`
	GlobalArgs  []schemaArg     `json:"global_args"`
	Errors      []schemaError   `json:"errors"`
	Outcomes    []schemaOutcome `json:"outcomes"`
	Commands    []schemaCommand `json:"commands"`
	Extensions  map[string]any  `json:"extensions"`
}

type schemaOutput struct {
	TTY   string `json:"tty"`
	Piped string `json:"piped"`
}

type schemaArg struct {
	Name        string   `json:"name"`
	Short       string   `json:"short,omitempty"`
	Type        string   `json:"type"`
	Default     any      `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description"`
}

type schemaError struct {
	Kind        string `json:"kind"`
	ExitCode    int    `json:"exit_code"`
	Description string `json:"description"`
}

type schemaOutcome struct {
	Code        int    `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type schemaField struct {
	Name     string        `json:"name"`
	Type     string        `json:"type"`
	Nullable bool          `json:"nullable,omitempty"`
	Items    *schemaItems  `json:"items,omitempty"`
	Fields   []schemaField `json:"fields,omitempty"`
}

type schemaItems struct {
	Type   string        `json:"type"`
	Fields []schemaField `json:"fields,omitempty"`
}

type schemaCommand struct {
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	Effects      string         `json:"effects"`
	OutputKind   string         `json:"output_kind"`
	Cardinality  string         `json:"cardinality,omitempty"`
	MediaType    string         `json:"media_type,omitempty"`
	RequiresTTY  bool           `json:"requires_tty,omitempty"`
	Args         []schemaArg    `json:"args,omitempty"`
	OutputFields []schemaField  `json:"output_fields,omitempty"`
	Errors       []string       `json:"errors,omitempty"`
	Outcomes     []string       `json:"outcomes,omitempty"`
	Extensions   map[string]any `json:"extensions,omitempty"`
}

// Field shorthands for the command table.
func str(name string) schemaField     { return schemaField{Name: name, Type: "string"} }
func optStr(name string) schemaField  { return schemaField{Name: name, Type: "string", Nullable: true} }
func boolean(name string) schemaField { return schemaField{Name: name, Type: "boolean"} }
func integer(name string) schemaField { return schemaField{Name: name, Type: "integer"} }

// idArg is the optional session ID most commands take.
var idArg = schemaArg{Name: "ID", Type: "string", Description: "session ID; defaults to the newest session for this repo, or the only session"}

// baseErrors are the kinds Main reports for every command: a bad flag or argument, a failed stdout
// write, an interrupt, and any other failure.
var baseErrors = []string{kindUsage, kindIO, kindInterrupted, kindInternal}

// errorsOf is baseErrors plus a command's own kinds.
func errorsOf(extra ...string) []string { return append(slices.Clone(baseErrors), extra...) }

// sessionErrors is errorsOf plus the session-lookup failure most session commands report.
var sessionErrors = errorsOf(kindNotFound)

// schemaCommands is every command sortie dispatches, as the schema document describes it.
var schemaCommands = []schemaCommand{
	{
		Name: "run", Description: "Start a machine, run a launch profile on it, and attach; with --detach, print the session and return.",
		Effects: "non_idempotent", OutputKind: "data", Cardinality: "single",
		Args: []schemaArg{
			{Name: "--backend", Type: "string", Enum: []string{"agy", "grok", "provider", "ssh"}, Description: "backend (default: $SORTIE_BACKEND, else grok)"},
			{Name: "--host", Type: "string", Description: "[USER@]HOST[:PORT] for the ssh backend"},
			{Name: "--provider", Type: "string", Description: "external provider name for the provider backend (runs sortie-provider-<NAME>)"},
			{Name: "--provider-opt", Type: "string[]", Description: "KEY=VALUE option passed to the external provider (repeatable)"},
			{Name: "--env-file", Type: "path", Description: "NAME=VALUE lines exported to gauntlet or a script profile, uploaded over SSH; required keys are checked before the machine starts"},
			{Name: "--env", Short: "-e", Type: "string[]", Description: "NAME whose value, from sortie's environment, joins the env file (repeatable; wins over --env-file); NAME=VALUE is a usage error"},
			{Name: "--image", Type: "string", Description: "container image to run the script profile in"},
			{Name: "--detach", Short: "-d", Type: "boolean", Description: "start the run but do not attach"},
			{Name: "--keep", Type: "boolean", Description: "keep a cloud VM after the profile exits"},
			{Name: "--message", Type: "string", Description: "extra instructions for a cloud agent (no secrets)"},
			{Name: "--rendezvous", Type: "string", Enum: []string{"ntfy", "gitref", "tailnet"}, Description: "how a cloud VM reports its address (default ntfy; gitref needs a private repo; tailnet needs TS_AUTHKEY on the VM and this host on the tailnet)"},
			{Name: "PROFILE", Type: "string", Description: "required, after the flags: a launch profile (" + strings.Join(launchProfiles(), ", ") + "), or a path containing / to your own #! script"},
			{Name: "ARGS", Type: "string[]", Description: "after PROFILE, verbatim: arguments for the profile"},
		},
		OutputFields: []schemaField{str("id"), str("backend"), str("profile")},
		Errors:       errorsOf(kindTTYRequired),
		Extensions: map[string]any{
			"x-idempotency": "each run starts a new machine; no request key exists because the provider APIs take none",
			"x-attached":    "without --detach, run needs a terminal and attaches it instead of printing JSON",
		},
	},
	{
		Name: "attach", Description: "Reattach the terminal to the run (detach: Ctrl-b d).",
		Effects: "read_only", OutputKind: "opaque", MediaType: "application/octet-stream", RequiresTTY: true,
		Args: []schemaArg{idArg}, Errors: errorsOf(kindTTYRequired, kindNotFound),
	},
	{
		Name: "logs", Description: "Follow the run log.",
		Effects: "read_only", OutputKind: "opaque", MediaType: "text/plain",
		Args: []schemaArg{idArg}, Errors: sessionErrors,
	},
	{
		Name: "ssh", Description: "Open a shell on the machine, or run one command and exit with its status.",
		Effects: "non_idempotent", OutputKind: "opaque", MediaType: "application/octet-stream",
		Args:       []schemaArg{idArg, {Name: "COMMAND", Type: "string[]", Description: "command to run; without it, a shell that needs a terminal"}},
		Errors:     errorsOf(kindTTYRequired, kindNotFound),
		Extensions: map[string]any{"x-idempotency": "runs an arbitrary command", "x-remote-exit-status": true},
	},
	{
		Name: "exec", Description: "Run one command on the machine and exit with its status.",
		Effects: "non_idempotent", OutputKind: "opaque", MediaType: "application/octet-stream",
		Args:       []schemaArg{idArg, {Name: "COMMAND", Type: "string[]", Description: "command to run (required)"}},
		Errors:     errorsOf(kindUsage, kindNotFound),
		Extensions: map[string]any{"x-idempotency": "runs an arbitrary command", "x-remote-exit-status": true},
	},
	{
		Name: "status", Description: "Machine state and whether the profile still runs; asks a finished Grok agent to resume.",
		Effects: "idempotent", OutputKind: "data", Cardinality: "single",
		Args: []schemaArg{idArg},
		OutputFields: []schemaField{str("id"), str("backend"), optStr("repo"), optStr("branch"), str("profile"),
			str("machine"), optStr("machine_error"), str("run"), boolean("resumed")},
		Errors: sessionErrors,
	},
	{
		Name: "wait", Description: "Block until the profile exits, then exit with its status.",
		Effects: "read_only", OutputKind: "data", Cardinality: "single",
		Args:         []schemaArg{idArg, {Name: "--interval", Type: "duration", Default: "1m0s", Description: "poll period"}},
		OutputFields: []schemaField{str("id"), integer("exit_code")},
		Errors:       sessionErrors,
		Extensions:   map[string]any{"x-remote-exit-status": true},
	},
	{
		Name: "pull", Description: "Fetch a gauntlet run's commits and uncommitted work into refs/remotes/sortie-ID.",
		Effects: "idempotent", OutputKind: "data", Cardinality: "single",
		Args: []schemaArg{idArg},
		OutputFields: []schemaField{str("id"), {Name: "refs", Type: "array", Items: &schemaItems{Type: "object",
			Fields: []schemaField{str("ref"), str("subject")}}}},
		Errors: sessionErrors,
	},
	{
		Name: "ls", Description: "List sessions with machine state and installed versions.",
		Effects: "idempotent", OutputKind: "data", Cardinality: "bounded",
		OutputFields: []schemaField{{Name: "items", Type: "array", Items: &schemaItems{Type: "object", Fields: []schemaField{
			str("id"), str("backend"), str("machine"), optStr("repo"), optStr("branch"), str("profile"), str("created"),
			boolean("deploy_key"), optStr("sortie_version"), optStr("gauntlet_version"), optStr("microagent_version"),
			str("dir"), optStr("host"),
		}}}},
		Errors: errorsOf(),
	},
	{
		Name: "rm", Description: "Stop the run, release the machine, permanently delete its Grok conversation, and remove the session and deploy key.",
		Effects: "non_idempotent", OutputKind: "data", Cardinality: "single",
		Args: []schemaArg{{Name: "ID", Type: "string", Description: "session ID, or a Grok agent ID (bc-...) no session tracks, which needs --force; defaults to the newest session for this repo, or the only session"},
			{Name: "--all", Type: "boolean", Description: "remove every session"},
			{Name: "--force", Type: "boolean", Description: "remove despite unpushed work, a cloud shell session, or no connection"}},
		OutputFields: []schemaField{{Name: "removed", Type: "array", Items: &schemaItems{Type: "string"}}},
		Errors:       sessionErrors,
		Extensions:   map[string]any{"x-idempotency": "a removed session ID no longer resolves, so a repeat reports not_found"},
	},
	{
		Name: "prune", Description: "Forget archived or cancelled Grok sessions, preserving saved logs.",
		Effects: "idempotent", OutputKind: "data", Cardinality: "single",
		OutputFields: []schemaField{{Name: "removed", Type: "array", Items: &schemaItems{Type: "string"}}},
		Errors:       errorsOf(),
	},
	{
		Name: "doctor", Description: "Check local prerequisites for a backend and profile without starting anything.",
		Effects: "read_only", OutputKind: "data", Cardinality: "single",
		Args: []schemaArg{
			{Name: "--backend", Type: "string", Enum: []string{"agy", "grok", "provider", "ssh"}, Description: "backend to check"},
			{Name: "--host", Type: "string", Description: "[USER@]HOST[:PORT] for the ssh backend"},
			{Name: "--provider", Type: "string", Description: "external provider name for the provider backend"},
			{Name: "--profile", Type: "string", Default: "gauntlet", Enum: launchProfiles(), Description: "launch profile to check for"}},
		OutputFields: []schemaField{str("backend"), boolean("ok"), {Name: "checks", Type: "array", Items: &schemaItems{Type: "object",
			Fields: []schemaField{str("name"), str("status"), optStr("message")}}}},
		Errors: errorsOf(kindCheckFailed),
	},
	{
		Name: "update", Description: "Replace this binary with the latest checksum-verified release, keeping the old one as .prev.",
		Effects: "idempotent", OutputKind: "data", Cardinality: "single",
		Args: []schemaArg{{Name: "--check", Short: "-c", Type: "boolean", Description: "only report whether a newer release exists"}},
		OutputFields: []schemaField{str("current"), str("latest"), boolean("update_available"), boolean("changed"),
			optStr("previous")},
		Errors:   errorsOf(),
		Outcomes: []string{"update_available"},
	},
	{
		Name: "version", Description: "Print the version.",
		Effects: "read_only", OutputKind: "data", Cardinality: "single",
		OutputFields: []schemaField{str("name"), str("version")},
		Errors:       errorsOf(),
	},
	{
		Name: "help", Description: "Show help for the whole CLI or one command.",
		Effects: "read_only", OutputKind: "opaque", MediaType: "text/plain",
		Args:   []schemaArg{{Name: "COMMAND", Type: "string", Description: "command to describe"}},
		Errors: errorsOf(),
	},
	{
		Name: "schema", Description: "Print this capability document, or only the named command's entry.",
		Effects: "read_only", OutputKind: "data", Cardinality: "single",
		Args: []schemaArg{{Name: "COMMAND", Type: "string", Description: "command to narrow the document to"}},
		OutputFields: []schemaField{str("clispec"), str("name"), str("version"), str("description"),
			{Name: "output", Type: "object"}, {Name: "global_args", Type: "array", Items: &schemaItems{Type: "object"}}, {Name: "errors", Type: "array", Items: &schemaItems{Type: "object"}},
			{Name: "outcomes", Type: "array", Items: &schemaItems{Type: "object"}}, {Name: "commands", Type: "array", Items: &schemaItems{Type: "object"}}, {Name: "extensions", Type: "object"}},
		Errors: errorsOf(),
	},
}

// schema prints the capability document, narrowed to one command when args name it. It needs no
// network, credentials, or session store.
func (a *App) schema(args []string) error {
	args = stripDoubleDash(args)
	cmds := schemaCommands
	if len(args) > 0 {
		name := strings.Join(args, " ")
		if name == "list" { // a documented alias of ls, which the document names once
			name = "ls"
		}
		cmds = nil
		for _, c := range schemaCommands {
			if c.Name == name {
				cmds = []schemaCommand{c}
			}
		}
		if cmds == nil {
			return usageErrf("schema: %s", unknownCommandMsg(name))
		}
	}
	return a.emit(schemaDoc{
		Clispec:     clispecVersion,
		Name:        "sortie",
		Version:     a.Version,
		Description: "Start a remote machine and run a launch profile on it over SSH.",
		Output:      schemaOutput{TTY: outputText, Piped: outputText},
		GlobalArgs: []schemaArg{{Name: "--output", Short: "-o", Type: "string", Default: outputAuto,
			Enum: []string{outputAuto, outputText, outputJSON}, Description: "output format, before the command; auto is text"}},
		Errors: errorKinds,
		Outcomes: []schemaOutcome{{Code: exitUpdateAvailable, Name: "update_available",
			Description: "update --check found a newer release"}},
		Commands: cmds,
		Extensions: map[string]any{
			"x-remote-exit-status": "wait and ssh exit with the remote command's status (0-255), which can equal any code above",
		},
	})
}

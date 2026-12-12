package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/session"
)

func init() {
	for _, c := range schemaCommands {
		if c.Name == "status" {
			fields := append(slices.Clone(c.OutputFields), schemaField{Name: "inventory", Type: "object", Fields: inventoryFields})
			addCommand((*App).inspect, "inspect [--format TEMPLATE] [ID]",
				"Show machine and workload state and resource inventory.",
				"inspect --format '{{.ID}} {{.Machine}}' worker", "read_only",
				[]schemaArg{idArg, {Name: "--format", Type: "string", Description: "render a Go text template instead of default output"}}, fields...)
			break
		}
	}
}

type handler func(*App, context.Context, []string) error

var extraHandlers = map[string]handler{}

func addCommand(fn handler, usage, summary, example, effects string, args []schemaArg, fields ...schemaField) {
	name, _, _ := strings.Cut(usage, " ")
	extraHandlers[name] = fn
	if !slices.Contains(commandNames, name) {
		commandNames = append(commandNames, name)
	}
	var help strings.Builder
	help.WriteString("Usage: sortie " + usage + "\n\n" + summary + "\n")
	for _, arg := range args {
		if strings.HasPrefix(arg.Name, "-") {
			fmt.Fprintf(&help, "\n  %-20s %s", arg.Name, arg.Description)
		}
	}
	cmdUsage[name] = help.String() + "\n  -h, --help           show this help\n\nExample: sortie " + example + "\n"
	c := schemaCommand{Name: name, Description: summary, Effects: effects, Args: args, Errors: sessionErrors, OutputFields: fields, OutputKind: "data", Cardinality: "single"}
	if len(fields) == 0 {
		c.OutputKind = "opaque"
		c.Cardinality = ""
		c.MediaType = "text/plain"
	}
	if effects == "non_idempotent" {
		c.Extensions = map[string]any{"x-idempotency": summary}
	}
	if name == "events" || name == "stats" {
		c.OutputKind = "stream"
		c.Cardinality = ""
	}
	schemaCommands = append(schemaCommands, c)
}

func init() {
	addCommand((*App).rename, "rename ID NAME", "Change a local session name without changing the machine ID.", "rename worker renderer", "idempotent", []schemaArg{idArg, {Name: "NAME", Type: "string", Description: "new unique name"}}, str("id"), str("name"))
	const read = "read_only"
	const write = "non_idempotent"
	id := []schemaArg{idArg}
	addCommand((*App).cp, "cp [-r] SOURCE DESTINATION", "Copy one file or directory over SSH. Use ID:PATH on one side. Destination must be new.", "cp -r worker:/tmp/frames ./frames", write, []schemaArg{{Name: "-r", Type: "boolean", Description: "include directory contents, refusing links"}, {Name: "SOURCE", Type: "path", Description: "local path or ID:PATH"}, {Name: "DESTINATION", Type: "path", Description: "new local path or ID:PATH"}}, str("id"))
	for _, action := range []struct{ name, description string }{
		{"start", "Rerun a stopped or completed script on its existing machine."},
		{"stop", "Stop a workload, preserving its machine and files."},
		{"restart", "Stop then rerun a script on its existing machine."},
		{"resume", "Ask a supported cloud agent to resume its turn."},
	} {
		op := action.name
		addCommand(func(a *App, ctx context.Context, args []string) error {
			return a.withTarget(ctx, args, func(s *session.Session) error {
				if err := a.control(ctx, s, op); err != nil {
					return err
				}
				if a.json {
					return a.emit(map[string]string{"id": s.ID, "action": op})
				}
				fmt.Fprintln(a.Out, s.ID)
				return nil
			})
		}, op+" [ID]", action.description, op+" worker", write, id, str("id"), str("action"))
	}
	addCommand((*App).keepalive, "keepalive [--interval DUR] ID...", "Poll cloud agents and resume ended turns until interrupted.", "keepalive worker", "idempotent", []schemaArg{{Name: "--interval", Type: "duration", Description: "poll interval (default 10m)"}, {Name: "ID", Type: "string[]", Description: "session IDs or names"}})
	addCommand((*App).info, "info", "Show the local version, backends, profiles and session count.", "-o json info", read, nil, str("version"), integer("sessions"), stringsField("backends"), stringsField("profiles"))
	addCommand((*App).stats, "stats [--no-stream] [ID | --all]", "Sample Linux CPU, memory, disk and network counters over SSH. JSON streams one sample per line.", "stats --no-stream worker", read, []schemaArg{idArg, {Name: "--all", Type: "boolean", Description: "sample all saved sessions"}, {Name: "--no-stream", Type: "boolean", Description: "sample once per session and exit"}}, str("id"), integer("cpu_percent"), integer("memory_used_kib"), integer("memory_total_kib"), integer("disk_used_kib"), integer("disk_total_kib"), integer("rx_bytes"), integer("tx_bytes"))
	work := func(op string) handler {
		return func(a *App, ctx context.Context, args []string) error { return a.workFiles(ctx, op, args) }
	}
	addCommand(work("top"), "top [ID]", "Show processes by CPU use without command arguments.", "top worker", read, id)
	addCommand(work("diff"), "diff [ID]", "Show tracked changes in the Gauntlet checkout since launch.", "diff review", read, id)
	dest := schemaArg{Name: "DEST", Type: "path", Description: "new local directory"}
	addCommand(work("artifacts"), "artifacts ls ID | artifacts pull ID DEST", "List or copy the script's artifacts/ directory.", "artifacts ls worker", write, []schemaArg{
		{Name: "ACTION", Type: "string", Enum: []string{"ls", "pull"}, Description: "list or retrieve"}, idArg, dest,
	})
	addCommand(work("export"), "export ID DEST", "Copy the script's artifacts/ directory to a new local directory.", "export worker ./results", write, []schemaArg{idArg, dest}, str("id"))
}

func stringsField(name string) schemaField {
	return schemaField{Name: name, Type: "array", Items: &schemaItems{Type: "string"}}
}

func (a *App) withTarget(ctx context.Context, args []string, fn func(*session.Session) error) error {
	if len(args) > 1 {
		return usageErrf("expected at most one ID or name")
	}
	return a.withSession(ctx, args, fn)
}

func (a *App) info(_ context.Context, args []string) error {
	if len(args) > 0 {
		return usageErrf("info takes no arguments")
	}
	all, err := a.Store.List()
	if err != nil {
		return err
	}
	if a.json {
		return a.emit(map[string]any{"version": a.Version, "sessions": len(all), "backends": backend.Names(), "profiles": launchProfiles()})
	}
	fmt.Fprintf(a.Out, "Sortie %s\nSessions: %d\nBackends: %s\nProfiles: %s\n", a.Version, len(all), strings.Join(backend.Names(), ", "), strings.Join(launchProfiles(), ", "))
	return nil
}

func (a *App) rename(ctx context.Context, args []string) error {
	if len(args) != 2 || args[0] == "" || !session.ValidName(args[1]) {
		return usageErrf("rename expects ID and a valid NAME")
	}
	s, err := a.resolve(ctx, args[0])
	if err != nil {
		return err
	}
	if err = a.Store.Rename(s.ID, args[1]); err != nil {
		return err
	}
	if a.json {
		return a.emit(map[string]string{"id": s.ID, "name": args[1]})
	}
	fmt.Fprintln(a.Out, s.ID, args[1])
	return nil
}

func (a *App) removalPlan(ids []string) error {
	if a.json {
		return a.emit(map[string]any{"targets": ids})
	}
	for _, id := range ids {
		fmt.Fprintln(a.Out, id)
	}
	return nil
}

func (a *App) topicHelp(kind, name string) error {
	switch kind {
	case "profile":
		if !slices.Contains(launchProfiles(), name) {
			return usageErrf("unknown profile (see sortie profiles)")
		}
		if name == "docker" {
			fmt.Fprintln(a.Out, "Usage: sortie run -d --keep docker\n\nInstall and start Docker Engine on the worker. Use --keep to retain a cloud VM after readiness.\nSee docs/profiles/docker.md")
			return nil
		}
		args := " [ARGS...]"
		help := profileHelp[name]
		if help.description != "" {
			args = ""
			if help.args != "" {
				args = " " + help.args
			}
		}
		fmt.Fprintf(a.Out, "Usage: sortie run [OPTIONS] %s%s\n", name, args)
		if help.description != "" {
			fmt.Fprintf(a.Out, "\n%s\n", help.description)
		}
		env := profileEnvs[name]
		if len(env.required) > 0 {
			fmt.Fprintln(a.Out, "Required keys:", strings.Join(env.required, ", "))
		}
		if len(env.paired) > 0 {
			fmt.Fprintln(a.Out, "Optional together:", strings.Join(env.paired, ", "))
		}
		fmt.Fprintf(a.Out, "Check prerequisites with sortie doctor --profile=%s\nSee docs/profiles/%s.md\n", name, name)
	case "backend":
		if !slices.Contains(backend.Names(), name) {
			return usageErrf("unknown backend (see sortie run --help)")
		}
		opts := map[string]string{"ssh": " --host=user@server", "provider": " --provider=NAME"}[name]
		fmt.Fprintf(a.Out, "Usage: sortie run --backend=%s%s PROFILE [ARGS...]\nCheck with sortie doctor --backend=%s%s\nSee docs/backend/%s.md\n", name, opts, name, opts, name)
	case "rendezvous":
		desc := map[string]string{"ntfy": "post the address to a temporary topic", "gitref": "use a hidden ref in the private repository", "tailnet": "use a Grok TS_AUTHKEY secret and MagicDNS"}[name]
		if desc == "" {
			return usageErrf("unknown rendezvous (see sortie run --help)")
		}
		fmt.Fprintf(a.Out, "Usage: sortie run --rendezvous=%s PROFILE [ARGS...]\nCloud address discovery: %s\nSee docs/rendezvous/%s.md\n", name, desc, name)
	}
	return nil
}

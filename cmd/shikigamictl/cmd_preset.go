package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/NooBeeID/shikigami/internal/ipc"
)

const presetUsage = "penggunaan: shikigamictl preset list|add|rm ..."

type presetItem struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Provider string            `json:"provider"`
	Command  string            `json:"command"`
	Env      map[string]string `json:"env"`
}

type envFlag map[string]string

func (e envFlag) String() string { return "" }
func (e envFlag) Set(v string) error {
	k, val, ok := strings.Cut(v, "=")
	if !ok || strings.TrimSpace(k) == "" {
		return fmt.Errorf("env harus berbentuk KEY=VALUE: %q", v)
	}
	e[k] = val
	return nil
}

func init() {
	RegisterCommand(Command{
		Name:    "preset",
		Summary: "Launch preset (mis. claude kantor): list|add|rm",
		Run:     runPreset,
	})
}

func runPreset(ctx context.Context, c *ipc.Client, args []string) error {
	if len(args) == 0 {
		return errors.New(presetUsage)
	}
	switch args[0] {
	case "list":
		var res struct {
			Presets []presetItem `json:"presets"`
		}
		if err := c.Call("presets.list", map[string]any{}, &res); err != nil {
			return err
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 8, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tPROVIDER\tCOMMAND")
		for _, p := range res.Presets {
			cmd := p.Command
			if cmd == "" {
				cmd = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", p.ID, p.Name, p.Provider, cmd)
		}
		return tw.Flush()
	case "add":
		const usage = `penggunaan: shikigamictl preset add --name NAMA --provider claude|codex|shell [--command "claude-ac --flag"] [--env K=V]...`
		fs := flag.NewFlagSet("preset add", flag.ContinueOnError)
		name := fs.String("name", "", "nama preset")
		prov := fs.String("provider", "", "jenis dasar: claude, codex, atau shell")
		command := fs.String("command", "", "perintah kustom (binary + argumen)")
		env := envFlag{}
		fs.Var(env, "env", "env tambahan KEY=VALUE (boleh diulang)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *name == "" || *prov == "" || fs.NArg() > 0 {
			return errors.New(usage)
		}
		var out presetItem
		in := map[string]any{"name": *name, "provider": *prov, "command": *command}
		if len(env) > 0 {
			in["env"] = map[string]string(env)
		}
		if err := c.Call("presets.upsert", in, &out); err != nil {
			return err
		}
		fmt.Printf("preset %q dibuat (id %s)\n", out.Name, out.ID)
		return nil
	case "rm":
		if len(args) != 2 {
			return errors.New("penggunaan: shikigamictl preset rm <id>")
		}
		var raw json.RawMessage
		if err := c.Call("presets.delete", map[string]any{"id": args[1]}, &raw); err != nil {
			return err
		}
		fmt.Println("preset dihapus")
		return nil
	}
	return errors.New(presetUsage)
}

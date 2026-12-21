package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func testInventory() *Inventory {
	return &Inventory{Instances: map[string]*Instance{
		`db1.test`:  {System: `arm_db`},
		`db1.prod`:  {System: `arm_db`},
		`web1.test`: {System: `web`, Tags: []string{`canary`}},
		`web1.prod`: {System: `web`},
	}}
}

// checkError fails the test unless err contains want, or is nil when want is empty.
func checkError(t *testing.T, err error, want string) {
	t.Helper()
	switch {
	case want == `` && err != nil:
		t.Fatalf(`unexpected error: %v`, err)
	case want != `` && err == nil:
		t.Fatalf(`expected an error containing %q`, want)
	case want != `` && !strings.Contains(err.Error(), want):
		t.Fatalf(`expected an error containing %q, got %q`, want, err)
	}
}

func TestDeployAndPushRequirePatterns(t *testing.T) {
	for _, cmd := range []*cobra.Command{deployCmd, pushCmd} {
		checkError(t, cmd.ValidateArgs(nil), cmd.Name()+` requires at least one instance pattern`)
		checkError(t, cmd.ValidateArgs([]string{`*`}), ``)
	}
	checkError(t, buildCmd.ValidateArgs(nil), ``)
}

func TestMatchInstances(t *testing.T) {
	for _, test := range []struct {
		name     string
		exclude  []string
		patterns []string
		want     []string
		err      string
	}{
		{name: `system`, patterns: []string{`arm_db`}, want: []string{`db1.prod`, `db1.test`}},
		{name: `several`, patterns: []string{`web1.test`, `db1.*`}, want: []string{`web1.test`, `db1.prod`, `db1.test`}},
		{name: `exclude system`, exclude: []string{`arm_*`}, patterns: []string{`*.test`}, want: []string{`web1.test`}},
		{name: `exclude instance`, exclude: []string{`*.prod`}, patterns: []string{`*`}, want: []string{`db1.test`, `web1.test`}},
		{name: `exclude tag`, exclude: []string{`canary`}, patterns: []string{`web`}, want: []string{`web1.prod`}},
		{name: `exclude everything`, exclude: []string{`*`}, patterns: []string{`*`}, err: `after exclusion patterns applied`},
		{name: `no match`, patterns: []string{`nope`}, err: `did not match anything`},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := testInventory().matchInstances(test.exclude, test.patterns...)
			checkError(t, err, test.err)
			if err == nil && !reflect.DeepEqual(got, test.want) {
				t.Fatalf(`got %q, want %q`, got, test.want)
			}
		})
	}
}

func TestRunArgs(t *testing.T) {
	for _, test := range []struct {
		name     string
		line     []string
		patterns []string
		command  []string
		err      string
	}{
		{name: `dash`, line: []string{`db1.test`, `web1.test`, `--`, `systemctl`, `-q`, `x`},
			patterns: []string{`db1.test`, `web1.test`}, command: []string{`systemctl`, `-q`, `x`}},
		{name: `dash allows an instance name as command`, line: []string{`db1.test`, `--`, `web1.test`},
			patterns: []string{`db1.test`}, command: []string{`web1.test`}},
		{name: `dash without patterns`, line: []string{`--`, `uptime`}, err: `requires at least one instance pattern`},
		{name: `dash without command`, line: []string{`db1.test`, `--`}, err: `requires a command`},
		{name: `old form`, line: []string{`*.test`, `sudo`, `reboot`},
			patterns: []string{`*.test`}, command: []string{`sudo`, `reboot`}},
		{name: `old form without patterns`, line: []string{`uptime`}, err: `expects an instance pattern`},
		{name: `old form with two instances`, line: []string{`db1.test`, `web1.test`, `uptime`}, err: `"web1.test" is an instance`},
	} {
		t.Run(test.name, func(t *testing.T) {
			// A fresh command, since pflag remembers the position of "--" between parses.
			cmd := &cobra.Command{Use: `run`}
			err := cmd.ParseFlags(test.line)
			if err != nil {
				t.Fatal(err)
			}
			dash := cmd.ArgsLenAtDash()
			patterns, command, err := splitRunArgs(cmd.Flags().Args(), dash)
			if err == nil {
				err = testInventory().checkRunCommand(command, dash)
			}
			checkError(t, err, test.err)
			if err != nil {
				return
			}
			if !reflect.DeepEqual(patterns, test.patterns) || !reflect.DeepEqual(command, test.command) {
				t.Fatalf(`got %q and %q, want %q and %q`, patterns, command, test.patterns, test.command)
			}
		})
	}
}

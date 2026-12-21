package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(runCmd)
}

var runCmd = &cobra.Command{
	Use:   `run <instance-pattern>... -- <command>...`,
	Short: `Runs a command on managed hosts.`,
	Long: `Run runs a command on managed hosts in an optional Nix shell.

Everything before "--" is an instance pattern and everything after it is the command.  Without "--", the first argument
is the only instance pattern and the rest is the command.`,
	Args: func(cmd *cobra.Command, args []string) error {
		_, _, err := splitRunArgs(args, cmd.ArgsLenAtDash())
		return err
	},
	RunE: runCommand,
}

// splitRunArgs separates instance patterns from the command to run on them.  The dash is the number of arguments that
// came before "--", or negative if there was none, as returned by cobra's ArgsLenAtDash.
func splitRunArgs(args []string, dash int) (patterns, command []string, err error) {
	if dash < 0 {
		if len(args) < 2 {
			return nil, nil, fmt.Errorf(`run expects an instance pattern followed by a command to run`)
		}
		return args[:1], args[1:], nil
	}
	patterns, command = args[:dash], args[dash:]
	if len(patterns) == 0 {
		return nil, nil, fmt.Errorf(`run requires at least one instance pattern before "--"; pass '*' to target every instance`)
	}
	if len(command) == 0 {
		return nil, nil, fmt.Errorf(`run requires a command after "--"`)
	}
	return patterns, command, nil
}

// checkRunCommand rejects a command given without "--" that starts with the name of an instance.  That happens when
// several instances are listed, and would run the second name as a command on the first instance.
func (inv *Inventory) checkRunCommand(command []string, dash int) error {
	if dash >= 0 {
		return nil
	}
	if _, isInstance := inv.Instances[command[0]]; isInstance {
		return fmt.Errorf(`%q is an instance, not a command; use 'run <pattern>... -- <command>...' for several patterns`, command[0])
	}
	return nil
}

func runCommand(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	//TODO: support user@pattern
	dash := cmd.ArgsLenAtDash()
	patterns, command, err := splitRunArgs(args, dash)
	if err != nil {
		return err
	}
	err = inv.checkRunCommand(command, dash)
	if err != nil {
		return err
	}
	instances, err := inv.matchInstances(nil, patterns...)
	if err != nil {
		return err
	}
	err = generateSshConfig(cmd.Context())
	if err != nil {
		return err
	}
	failed := 0
	for _, instance := range instances {
		println(`##`, instance)
		err := runCommandOn(ctx, instance, command)
		if err != nil {
			println(`!!`, err.Error())
			failed++
		}
	}
	switch failed {
	case 0:
		return nil
	case 1:
		return fmt.Errorf(`one instance failed`)
	}
	return fmt.Errorf(`%v instances failed`, failed)
}

func runCommandOn(ctx context.Context, instance string, command []string) error {
	proc := exec.CommandContext(ctx, `ssh`, append([]string{
		`-F`, filepath.Join(tmp, `ssh_config`), instance,
	}, command...)...)
	proc.Stdout = os.Stdout
	proc.Stderr = os.Stderr
	proc.Stdin = os.Stdin
	return proc.Run()
}

// buildShell builds a Nix expression at path similar to how nix-shell does it and returns a path to it in the Nix
// store.
func buildShell(ctx context.Context, path string) (string, error) {
	// https://github.com/NixOS/nix/blob/27444d40cf726129334899a42d68d69f73baa988/src/nix-build/nix-build.cc
	// https://github.com/NixOS/nixpkgs/blob/master/pkgs/build-support/mkshell/default.nix

	panic(`TODO`)

	// mkshell produces an intentionally broken derivation which is treated specially by nix / nix-build / nix-shell
	// to produce a file like:
	/*
		rm -rf '/tmp/nix-shell-50765-0'
		[ -n "$PS1" ] && [ -e ~/.bashrc ] && source ~/.bashrc
		p=$PATH
		dontAddDisableDepTrack=1
		[ -e $stdenv/setup ] && source $stdenv/setup
		PATH=$PATH:$p
		unset p;
		PATH="/nix/store/mp1q3wb5jdx85jklmhywqswqkk9wrkg1-bash-interactive-4.4-p23/bin:$PATH"
		SHELL=/nix/store/mp1q3wb5jdx85jklmhywqswqkk9wrkg1-bash-interactive-4.4-p23/bin/bash
		set +e;
		[ -n "$PS1" ] && PS1='\n\[\033[1;32m\][nix-shell:\w]\$\[\033[0m\] '
		if [ "$(type -t runHook)" = function ]; then runHook shellHook; fi
		unset NIX_ENFORCE_PURITY
		shopt -u nullglob
		unset TZ
		shopt -s execfail
		/bin/true
		exit
	*/
	// This file is run with "bash --rcfile /tmp/nix-shell-38231-0/rc" and it, along with the tempdir, is removed
	// by the parent process after bash exits.
	//
	// In order to replicate this in a more maintainable way, we have <nix/shell.nix> that overlays pkgs.mkShell with
	// our own variant that has its own phases and buildPhase that captures the build environment.  (We assume that all
	// the complexity in nix-build.cc is a vestige meant to allow hacking on unbuilt derivations.)
}

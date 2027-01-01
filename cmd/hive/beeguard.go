package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// The bee command guard: hive marks every bee tab with HIVE_ROLE=bee, and
// main refuses the queen's commands there. It stops mistakes of a confused
// bee; it is not a security boundary, because an agent can unset the variable.

const (
	envRole      = "HIVE_ROLE"       // "bee" in every bee tab; never set for the queen
	envBee       = "HIVE_BEE"        // the bee's name ("queen" in a queen tab hive started)
	envBeeConfig = "HIVE_BEE_CONFIG" // hive.yaml of the hive that started the bee

	roleBee = "bee"

	beeCommandsDeny  = "deny"
	beeCommandsAllow = "allow"
)

var beeCommandModes = []string{beeCommandsDeny, beeCommandsAllow}

// beeAccess says what a bee may do with one command.
type beeAccess struct {
	open     bool   // reads, or writes only the bee's own log line or signal
	readFlag string // a queen command is open with this flag, which makes it only print
	ctlFlag  string // an open command is the queen's with this flag
}

var (
	beeOpen   = beeAccess{open: true}
	queenOnly = beeAccess{}
	queenDry  = beeAccess{readFlag: "dry-run"}
)

// beeCommands holds every hive command by one rule: write and control
// commands are the queen's; read commands, log and signal are open. The
// longest matching key wins ("eval real" before "eval").
// docs/tech/concepts/bee-commands.md lists the same decisions.
var beeCommands = map[string]beeAccess{
	// Read commands, log and signal.
	"ask list":           beeOpen,
	"ask show":           beeOpen,
	"bee list":           beeOpen,
	"brief":              beeOpen,
	"cell list":          beeOpen,
	"cell show":          beeOpen,
	"comb list":          beeOpen,
	"config answer list": beeOpen,
	"config check":       beeOpen,
	"config get":         beeOpen,
	"config list":        beeOpen,
	"config path":        beeOpen,
	"config schema":      beeOpen,
	"doctor":             {open: true, ctlFlag: "fix"},
	"eval":               beeOpen, // runs on a fake host
	"forage status":      beeOpen,
	"guard status":       beeOpen,
	"help":               beeOpen,
	"inbox":              beeOpen,
	"log add":            beeOpen,
	"queens":             beeOpen,
	"read":               beeOpen,
	"report":             beeOpen,
	"schedule list":      beeOpen,
	"signal send":        beeOpen,
	"skill print":        beeOpen,
	"stats":              beeOpen,
	"status":             beeOpen,
	"version":            beeOpen,

	// Write and control commands.
	"adopt":             queenOnly,
	"answer":            queenOnly,
	"at":                queenOnly,
	"bee add":           queenDry,
	"bee rename":        queenDry,
	"bee rm":            queenDry,
	"bee set":           queenDry,
	"bee sync":          queenOnly,
	"cell add":          queenOnly,
	"cell cancel":       queenOnly,
	"cell pause":        queenOnly,
	"cell done":         queenOnly,
	"cell resume":       queenOnly,
	"comb gc":           queenOnly,
	"comb sync":         queenOnly,
	"compact":           queenOnly,
	"config add":        queenDry,
	"config answer add": queenDry,
	"config answer rm":  queenDry,
	"config remove":     queenDry,
	"config set":        queenDry,
	"config unset":      queenDry,
	"decide":            queenOnly,
	"down":              queenOnly,
	"eval real":         queenDry, // starts real bees
	"eval run":          queenDry, // starts real bees
	"every":             queenOnly,
	"forage":            queenOnly,
	"guard install":     queenOnly,
	"guard uninstall":   queenOnly,
	"harvest":           {readFlag: "peek"}, // else it moves the harvest mark
	"keep":              queenOnly,
	"keeper":            queenOnly,
	"migrate":           queenDry,
	"release":           queenDry,
	"reply":             queenOnly,
	"reset":             queenOnly,
	"revive":            queenOnly,
	"rm":                queenOnly,
	"schedule pause":    queenOnly,
	"schedule resume":   queenOnly,
	"schedule rm":       queenOnly,
	"skill install":     queenOnly,
	"spawn":             queenOnly,
	"stop":              queenOnly,
	"tell":              queenDry,
	"up":                queenOnly,
	"update":            {readFlag: "check"},
}

// beeCommand finds the entry of the command line argv (without "hive"). ok is
// false for a command hive does not have; dispatch reports that one.
func beeCommand(argv []string) (name string, acc beeAccess, rest []string, ok bool) {
	for n := min(3, len(argv)); n > 0; n-- {
		name = strings.Join(argv[:n], " ")
		if acc, ok = beeCommands[name]; ok {
			return name, acc, argv[n:], true
		}
	}
	return "", beeAccess{}, nil, false
}

// refuseBee returns the refusal of command line argv in a bee session, or "".
// A session without HIVE_ROLE=bee (the queen, the human, the keeper) is never
// refused.
func refuseBee(argv []string) string {
	if os.Getenv(envRole) != roleBee {
		return ""
	}
	name, acc, rest, ok := beeCommand(argv)
	if !ok {
		return ""
	}
	if acc.open {
		if acc.ctlFlag == "" || !mentionsFlag(rest, acc.ctlFlag) {
			return ""
		}
		name += " --" + acc.ctlFlag
	} else if acc.readFlag != "" && boolFlagSet(rest, acc.readFlag) {
		return ""
	}
	if beeCommandsAllowed() {
		return ""
	}
	who := "a bee"
	if bee := os.Getenv(envBee); bee != "" {
		who = "bee " + bee
	}
	return fmt.Sprintf(`hive %s: this command is for the queen (you are %s); send the queen a note with: hive signal send "text"`, name, who)
}

// beeCommandsAllowed reads guards.bee_commands from the hive.yaml of the hive
// that started this bee, never from --config, --project or HIVE_CONFIG: those
// may name another project. Without a readable, valid file the answer is deny.
func beeCommandsAllowed() bool {
	path := os.Getenv(envBeeConfig)
	if path == "" {
		return false
	}
	cfg, err := LoadConfig(path)
	return err == nil && cfg.Guards.BeeCommands == beeCommandsAllow
}

// valuelessFlags are the boolean flags of the commands with a readFlag.
var valuelessFlags = []string{"adaptive", "check", "collect", "comb", "dormant", "dry-run", "force", "json", "peek", "queens", "yes"}

// boolFlagSet reports whether args surely turn on the boolean flag name. It
// says no when the word may be the value of the flag before it
// (`--model --dry-run`), comes after "--", or name is also given a value.
func boolFlagSet(args []string, name string) bool {
	set, valueNext := false, false
	for _, a := range args {
		if a == "--" {
			break
		}
		if !strings.HasPrefix(a, "-") {
			valueNext = false
			continue
		}
		flagName, _, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if flagName == name {
			if hasValue {
				return false
			}
			set = set || !valueNext
		}
		valueNext = !hasValue && !slices.Contains(valuelessFlags, flagName)
	}
	return set
}

// mentionsFlag reports whether any of args is the flag name, with or without
// a value.
func mentionsFlag(args []string, name string) bool {
	return slices.ContainsFunc(args, func(a string) bool {
		flagName, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		return strings.HasPrefix(a, "-") && flagName == name
	})
}

// asksHelp reports whether args hold a help flag before "--".
func asksHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if isHelpFlag(a) {
			return true
		}
	}
	return false
}

// withoutBeeIdentity drops the variables that mark a bee session, so a keeper
// started from one does not act as that bee.
func withoutBeeIdentity(env []string) []string {
	return slices.DeleteFunc(env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == envRole || name == envBee || name == envBeeConfig
	})
}

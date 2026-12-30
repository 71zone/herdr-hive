package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed skills/herdr-hive/SKILL.md
var skillText string

// skillDirs maps a --to shortcut to the directory that holds that agent's skills.
var skillDirs = map[string]string{
	"omp":    "~/.omp/agent/skills",
	"claude": "~/.claude/skills",
}

func cmdSkill(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hive skill install [--to omp|claude|DIR] | print")
	}
	switch args[0] {
	case "print":
		fmt.Print(skillText)
		return nil
	case "install":
		c := newCommon("skill install")
		to := c.fs.String("to", "omp", "")
		if _, err := c.parse(args[1:]); err != nil {
			return err
		}
		dir := *to
		if d, ok := skillDirs[dir]; ok {
			dir = d
		}
		p, err := installSkillFor(*to, expandHome(dir))
		if err != nil {
			return err
		}
		fmt.Println("installed", p)
		return nil
	}
	return fmt.Errorf("unknown skill subcommand %q", args[0])
}

// installSkill writes <skillsDir>/herdr-hive/SKILL.md and returns its path.
func installSkill(skillsDir string) (string, error) {
	d := filepath.Join(skillsDir, "herdr-hive")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(d, "SKILL.md")
	return p, os.WriteFile(p, []byte(skillText), 0o644)
}

// noticeExtensionPath is where `skill install --to to` puts the omp notice
// extension, beside the skills directory; "" for a target that gets none.
func noticeExtensionPath(to, skillsDir string) string {
	if to != "omp" {
		return ""
	}
	return filepath.Join(filepath.Dir(skillsDir), "extensions", "hive-notices.ts")
}

// installSkillFor installs the skill into skillsDir and, for omp, the notice
// extension; it returns the paths it wrote.
func installSkillFor(to, skillsDir string) (string, error) {
	p, err := installSkill(skillsDir)
	ext := noticeExtensionPath(to, skillsDir)
	if err != nil || ext == "" {
		return p, err
	}
	if err := os.MkdirAll(filepath.Dir(ext), 0o755); err != nil {
		return "", err
	}
	if err := writeFileAtomic(ext, []byte(noticeExtension)); err != nil {
		return "", err
	}
	return p + " and " + ext, nil
}

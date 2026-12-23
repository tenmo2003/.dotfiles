// Package proc reads what Linux tells about a running process in /proc.
package proc

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Start returns a process's start time as written in field 22 of /proc/<pid>/stat,
// or "" when the process does not exist.
func Start(pid int) string { return statField(pid, 22) }

func Parent(pid int) int {
	parent, _ := strconv.Atoi(statField(pid, 4))
	return parent
}

func Args(pid int) []string {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil || len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
}

func statField(pid, field int) string {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return ""
	}
	// comm (field 2) may contain spaces and parentheses, so count fields after the last ')'.
	s := string(data)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return ""
	}
	fields := strings.Fields(s[i+1:])
	if field-3 >= len(fields) {
		return ""
	}
	return fields[field-3]
}

// Ancestor finds the closest process above pid that runs the named program, either directly or
// as a script (node /usr/bin/codex). args start at the program.
func Ancestor(pid int, program string) (ancestor int, args []string, ok bool) {
	for pid = Parent(pid); pid > 1; pid = Parent(pid) {
		if args := Args(pid); position(args, program) >= 0 {
			return pid, args[position(args, program):], true
		}
	}
	return 0, nil, false
}

func position(args []string, program string) int {
	for i, arg := range args[:min(len(args), 2)] {
		// NOTE: only the exact name: a hook script such as codex.sh is not the agent.
		if filepath.Base(arg) == program {
			return i
		}
	}
	return -1
}

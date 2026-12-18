// Package cliargs parses the launch arguments the application understands.
package cliargs

import "strings"

// Connect returns the connection ID passed with --connect or --connect=ID.
// Shortcuts created by the app use --connect, and later instances forward
// their arguments to the first one through MyGo's single instance lock.
func Connect(args []string) (string, bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if value, ok := strings.CutPrefix(arg, "--connect="); ok {
			if value = strings.TrimSpace(value); value != "" {
				return value, true
			}
			continue
		}
		if arg != "--connect" || i+1 >= len(args) {
			continue
		}
		i++
		value := strings.TrimSpace(args[i])
		if value == "" || strings.HasPrefix(value, "-") {
			continue
		}
		return value, true
	}
	return "", false
}

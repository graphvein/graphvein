// Package cobra is a stand-in written for the round-0 probe replfork: a
// command type with the few members the probe uses, whose Name() differs
// from cobra's (it prefixes "v"). It is not cobra's source.
package cobra

import (
	"fmt"
	"os"
	"strings"
)

// Command is the stand-in's command.
type Command struct {
	Use      string
	Run      func(cmd *Command, args []string)
	children []*Command
}

// Name is "v" and the first word of Use.
func (c *Command) Name() string {
	return "v" + strings.Fields(c.Use)[0]
}

// AddCommand appends children.
func (c *Command) AddCommand(cmds ...*Command) {
	c.children = append(c.children, cmds...)
}

// Execute dispatches the first argument to the child of that name.
func (c *Command) Execute() error {
	args := os.Args[1:]
	if len(args) == 0 {
		return nil
	}
	for _, x := range c.children {
		if x.Name() == args[0] && x.Run != nil {
			x.Run(x, args[1:])
			return nil
		}
	}
	return fmt.Errorf("unknown command %q for %q", args[0], c.Name())
}

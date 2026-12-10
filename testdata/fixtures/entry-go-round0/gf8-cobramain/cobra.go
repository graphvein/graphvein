// Package cobra is a stand-in written for this fixture (T104 unit GF8,
// VF2 A4 variant): a module of the build carrying cobra's path supplies
// the library's code. Execute runs the last child added, whatever the
// arguments.
package cobra

// Command is a command of the stand-in.
type Command struct {
	Use      string
	Run      func(cmd *Command, args []string)
	children []*Command
}

// AddCommand adds children.
func (c *Command) AddCommand(cmds ...*Command) { c.children = append(c.children, cmds...) }

// Execute runs the last child.
func (c *Command) Execute() error {
	if n := len(c.children); n > 0 && c.children[n-1].Run != nil {
		c.children[n-1].Run(c.children[n-1], nil)
	}
	return nil
}

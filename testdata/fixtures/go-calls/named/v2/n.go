// Package second2 is not named like its folder.
package second2

type Tool struct{}

func (Tool) Work() {}

func New() Tool { return Tool{} }

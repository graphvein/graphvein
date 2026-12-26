// Package clause is not named like its folder.
package clause

type Tool struct{}

func (Tool) Work() {}

func New() Tool { return Tool{} }

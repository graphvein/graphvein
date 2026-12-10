package ungated

// tweak changes the package's commands without naming cobra.
func tweak() {
	aCmd.Use = "alpha"
	aCmd.Run = runOther
	rootCmd.RemoveCommand(bCmd)
}

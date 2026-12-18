package procutil

// InstallTermination does nothing: Windows ends console processes without a
// signal to intercept.
func InstallTermination() (stop func()) {
	return func() {}
}

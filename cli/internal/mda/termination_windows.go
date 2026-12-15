package mda

// installTermination does nothing: Windows ends console processes without a
// signal to intercept.
func installTermination() (stop func()) {
	return func() {}
}

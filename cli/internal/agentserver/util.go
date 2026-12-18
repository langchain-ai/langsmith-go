package agentserver

// Port of langgraph_cli/util.py.

import (
	"fmt"
	"io"
)

// warnNonWolfiDistro recommends the Wolfi image to a config that builds on
// another distro.
func warnNonWolfiDistro(config *Object, out io.Writer) {
	if configDefault(config, "image_distro", defaultImageDistro) == "wolfi" {
		return
	}
	fmt.Fprintln(out, "⚠️  Security Recommendation: Consider switching to Wolfi Linux for enhanced security.")
	fmt.Fprintln(out, "   Wolfi is a security-oriented, minimal Linux distribution designed for containers.")
	fmt.Fprintln(out, `   To switch, add '"image_distro": "wolfi"' to your langgraph.json config file.`)
	fmt.Fprintln(out)
}

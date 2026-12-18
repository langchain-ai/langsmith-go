package agentserver

// Port of langgraph_cli/image_reference.py.

import (
	"fmt"
	"strings"
)

const digestSeparator = "@sha256:"

// imageReference is a Docker image reference without a digest: a repository
// and an optional tag.
type imageReference struct {
	repository string
	tag        string
	hasTag     bool
}

// parseImageReference splits a reference at the tag, which is what follows a
// colon in the last path segment (a colon before that is a registry port).
func parseImageReference(reference string) (imageReference, error) {
	if strings.Contains(reference, "@") {
		return imageReference{}, fmt.Errorf("%s carries a digest and cannot be tagged", pyRepr(reference))
	}
	pathStart := strings.LastIndex(reference, "/") + 1
	name, tag, found := strings.Cut(reference[pathStart:], ":")
	if !found {
		return imageReference{repository: reference}, nil
	}
	return imageReference{repository: reference[:pathStart] + name, tag: tag, hasTag: true}, nil
}

func (r imageReference) withTag(tag string) imageReference {
	return imageReference{repository: r.repository, tag: tag, hasTag: true}
}

// matchesDigest reports whether repoDigest is a digest of this repository.
func (r imageReference) matchesDigest(repoDigest string) bool {
	return strings.HasPrefix(repoDigest, r.repository+digestSeparator)
}

func (r imageReference) String() string {
	if !r.hasTag {
		return r.repository
	}
	return r.repository + ":" + r.tag
}

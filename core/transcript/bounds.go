package transcript

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// The strings that name or describe something are bounded as they are read, so
// that whatever is built from a transcript, a reply to a page included, holds
// no string of any length a damaged or crafted file chose
// (docs/plan/02-architecture.md section 4.1). Content, which is the text of
// blocks, tool arguments and tool results, is kept whole: what shows it cuts
// it.
const (
	// maxIDBytes is the longest id kept as it is: that of a line or of a tool
	// call. The app can address a message by an id no longer than this.
	maxIDBytes = 200
	// maxNameRunes bounds the name of a tool, a model or a block type, and the
	// other one-word fields of a line.
	maxNameRunes = 200
	// maxTitleRunes bounds a title and a git branch.
	maxTitleRunes = 500
	// maxPathRunes bounds a working directory.
	maxPathRunes = 4096
)

// hashedID starts the form of an id that is not kept as it is.
const hashedID = "sha256-"

// boundID returns the form under which an id is known. An id is what finds a
// message, or the result of a call, so unlike a name it cannot be cut: two that
// start alike would become one. One too long is replaced by its hash. An id
// that looks like such a hash is hashed too, so that no id of a file can be
// taken for the form of another. It is applied once, where an id is read.
func boundID(id string) string {
	if len(id) <= maxIDBytes && !strings.HasPrefix(id, hashedID) {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return hashedID + hex.EncodeToString(sum[:])
}

// cut cuts s after max characters.
func cut(s string, max int) string {
	n := 0
	for i := range s {
		if n == max {
			// A copy: a slice would keep the whole string in memory.
			return strings.Clone(s[:i])
		}
		n++
	}
	return s
}

func name(s string) string { return cut(s, maxNameRunes) }

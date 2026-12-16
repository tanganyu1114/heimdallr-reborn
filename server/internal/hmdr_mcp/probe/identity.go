package probe

import (
	"strconv"
	"strings"
)

// AnonymousCaller keys the answers of an installation that does not isolate
// the cache by caller credential.
const AnonymousCaller = "anon"

// Identity is the identity of one connectivity answer.
//
// It is a comparable value instead of a delimited string: a server name, a
// configuration name or a credential that happens to carry the delimiter of a
// concatenated key would otherwise make two distinct answers share one entry
// and answer one caller with the probe of another.
//
// The credential only ever appears as a hash prefix, and only when the cache
// isolates its answers by caller: the cache must not keep the tokens of the
// callers in memory, and the identity may show up in a log line.
type Identity struct {
	Caller   string
	Server   string
	Config   string
	Position string
}

// NewIdentity builds the identity of one answer. An empty caller keys the
// answers an installation that does not isolate the cache by credential
// shares.
func NewIdentity(caller, server, config string, position []int) Identity {
	return Identity{
		Caller:   caller,
		Server:   server,
		Config:   config,
		Position: encodePosition(position),
	}
}

// Target builds the identity of the probed service, which is the unit of the
// probe gate. It deliberately ignores the caller.
func Target(server, config string, position []int) Identity {
	return NewIdentity("", server, config, position)
}

// encodePosition renders a context position. The elements are integers, so the
// slash separated form is unambiguous.
func encodePosition(position []int) string {
	elements := make([]string, 0, len(position))
	for _, pathElement := range position {
		elements = append(elements, strconv.Itoa(pathElement))
	}
	return strings.Join(elements, "/")
}

// Canonical returns the length prefixed encoding of the identity, which the
// single flight uses as its key: two flights merge only when the four fields
// agree, whatever characters they contain.
func (i Identity) Canonical() string {
	var sb strings.Builder
	for _, field := range []string{i.Caller, i.Server, i.Config, i.Position} {
		sb.WriteString(strconv.Itoa(len(field)))
		sb.WriteByte(':')
		sb.WriteString(field)
	}
	return sb.String()
}

// String renders the identity for a log line or a throttle message.
func (i Identity) String() string {
	return strings.Join([]string{i.Caller, i.Server, i.Config, i.Position}, "|")
}

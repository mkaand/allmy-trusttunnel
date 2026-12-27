package model

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

const API = "1"
const Release = "v0.1.6"

var Invalid = errors.New("invalid or stale request")
var key = regexp.MustCompile("^[a-z0-9][a-z0-9_.-]{0,47}$")

func Valid(s string) bool { return key.MatchString(s) && !strings.Contains(s, "..") }

type Client struct {
	Slug, Label, Type, Notes string
	Enabled                  bool
	Created, Modified        int64
}
// Received and Sent retain the raw upstream inbound and outbound counters, respectively.
// In v1.3.1 these are client download and upload (see upstream pipe.rs).
type Counters struct{ Connections, Received, Sent *int64 }
type Stats struct {
 Counters
 Users map[string]Counters
 Sampled int64
 Epoch string
 Status string
 ClientStatus string
}
type Snapshot struct {
	API, Revision, Receipt, Server, State, Transport, Address, Hostname, Expires, Manager, Zone, Access string
	Protocols []string // Configured listener codecs, not negotiated client sessions.
	Clients                                                                                             []Client
	Stats                                                                                               Stats
	ReadOnly                                                                                            bool
	Refreshed                                                                                           int64
}
type Request struct {
	Action, Slug, NewSlug, Revision, Nonce, Password string
	Confirm                                bool
}

func (q Request) Valid() bool {
	if !Valid(q.Slug) || q.Revision == "" {
		return false
	}
	if q.Password != "" && (q.Action != "rotate" || len(q.Password) < 12 || len(q.Password) > 256 || strings.ContainsAny(q.Password, "\x00\r\n")) { return false }
 if q.Action == "profile" {
		return q.NewSlug == ""
	}
	return q.Confirm && regexp.MustCompile("^[a-f0-9]{32}$").MatchString(q.Nonce) &&
		((q.Action == "rename" && Valid(q.NewSlug) && q.NewSlug != q.Slug) || (slices.Contains([]string{"create", "delete", "enable", "disable", "rotate"}, q.Action) && q.NewSlug == ""))
}

type Profile struct{ URI, Config, PNG string }

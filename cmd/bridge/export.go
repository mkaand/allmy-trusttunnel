package main

import (
	"encoding/base64"
	m "example.com/tunnelconsole/internal/model"
	"github.com/pelletier/go-toml"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const profileName = "AllMy TrustTunnel"

func field(data *[]byte) (int, bool) {
	b := *data
	if len(b) == 0 {
		return 0, false
	}
	n := 1 << (b[0] >> 6)
	if len(b) < n || n > 4 {
		return 0, false
	}
	v := int(b[0] & 63)
	for _, x := range b[1:n] {
		v = v*256 + int(x)
	}
	*data = b[n:]
	return v, true
}
func checkLink(link, hostname, endpoint, slug, pass string) bool {
	if !strings.HasPrefix(link, "tt://?") {
		return false
	}
	b, e := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(link, "tt://?"))
	if e != nil {
		return false
	}
	fields := map[int]string{}
	for len(b) > 0 {
		key, ok := field(&b)
		if !ok {
			return false
		}
		size, ok := field(&b)
		if !ok || size > len(b) {
			return false
		}
		if _, ok = fields[key]; ok {
			return false
		}
		fields[key] = string(b[:size])
		b = b[size:]
	}
	// TrustTunnel v1.3.1 TlvTag::Name is 0x0C.
	return fields[12] == profileName && fields[1] == hostname && fields[2] == endpoint && fields[5] == slug && fields[6] == pass && (fields[7] == "" || fields[7] == "\x00") && (fields[9] == "" || fields[9] == "\x01") && fields[8] == ""
}
func (c Settings) check(p pair, target string) error {
	live, e := parse(p.Live)
	if e != nil || len(live.rows) == 0 {
		return m.Invalid
	}
	if target == "" { target, _ = live.rows[0].Get("username").(string) }
	_, e = c.generate(p, target)
	return e
}
func (c Settings) generate(p pair, slug string) (m.Profile, error) {
	var result m.Profile
	a, e := parse(p.Live)
	if e != nil {
		return result, e
	}
	var pass string
	for _, row := range a.rows {
		if row.Get("username") == slug {
			pass, _ = row.Get("password").(string)
		}
	}
	if pass == "" {
		return result, m.Invalid
	}
	chain, _, e := c.cert()
	if e != nil {
		return result, e
	}
	dir, e := os.MkdirTemp(c.State, "export-")
	if e != nil {
		return result, e
	}
	defer os.RemoveAll(dir)
	path := func(name string) string { return filepath.Join(dir, name) }
	cfg, e := toml.LoadFile(c.Main)
	if e != nil {
		return result, e
	}
	if raw, ok := cfg.Get("credentials_file").(string); !ok || c.absolute(raw) != c.Registry || cfg.Has("subscription") {
		return result, m.Invalid
	}
	cfg.Set("credentials_file", path("registry"))
	src, e := cfg.ToTomlString()
	if e != nil {
		return result, e
	}
	// The export CLI checks for a regular key path but never needs the live TLS key.
	host, err := toml.Marshal(map[string]any{"main_hosts": []map[string]string{{"hostname": c.Hostname, "cert_chain_path": path("chain"), "private_key_path": path("unused")}}})
	if err != nil {
		return result, err
	}
	for name, b := range map[string][]byte{"registry": p.Live, "main": []byte(src), "hosts": host, "chain": chain, "unused": {}} {
		if e = os.WriteFile(path(name), b, 0600); e != nil {
			return result, e
		}
	}
	args := []string{path("main"), path("hosts"), "-c", slug, "-a", c.endpoint(), "--name", profileName}
	for _, dns := range c.Resolvers {
		args = append(args, "--dns-upstream", dns)
	}
	result.Config, e = c.execute(c.Executable, append(args, "--format", "toml")...)
	if e != nil {
		return result, e
	}
	ep, e := toml.Load(result.Config)
	if e != nil {
		return result, e
	}
	addr, _ := ep.GetArray("addresses").([]string)
	if ep.Get("name") != profileName || !slices.Equal(addr, []string{c.endpoint()}) || ep.Get("hostname") != c.Hostname || ep.Get("username") != slug || ep.Get("password") != pass || ep.Get("skip_verification") != false || ep.Get("upstream_protocol") != c.Protocol {
		return result, m.Invalid
	}
	text, e := c.execute(c.Executable, append(args, "--format", "deeplink")...)
	if e != nil {
		return result, e
	}
	result.URI, _, _ = strings.Cut(text, "\n")
	if !checkLink(result.URI, c.Hostname, c.endpoint(), slug, pass) {
		return m.Profile{}, m.Invalid
	}
	return result, nil
}

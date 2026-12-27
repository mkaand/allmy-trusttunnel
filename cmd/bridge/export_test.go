package main

import (
	"encoding/base64"
	"testing"
)

// Synthetic v1.3.1 TLV values fit into one-byte lengths.
func TestFixedProfileName(t *testing.T) {
	for _, slug := range []string{"example-device", "second-device"} {
		for _, name := range []string{profileName, "", "Example", "AllMy TrustTunnel · " + slug} {
			var data []byte
			fields := []struct {
				tag byte
				value string
			}{
				{1, "vpn.example.com"}, {2, "192.0.2.10:443"},
				{5, slug}, {6, "synthetic-password"}, {12, name},
			}
			for _, f := range fields {
				if f.tag == 12 && name == "" {
					continue
				}
				data = append(data, f.tag, byte(len(f.value)))
				data = append(data, f.value...)
			}
			link := "tt://?" + base64.RawURLEncoding.EncodeToString(data)
			if checkLink(link, "vpn.example.com", "192.0.2.10:443", slug, "synthetic-password") != (name == profileName) {
				t.Fatal("unexpected server display name validation")
			}
		}
	}
}

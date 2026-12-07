package outbound

import "net"

var (
	// awsIPv6Metadata is the EC2 instance metadata service's IPv6 address.
	// 169.254.0.0/16 and fe80::/10 are covered by IsLinkLocalUnicast.
	awsIPv6Metadata = net.ParseIP("fd00:ec2::254")
	// alibabaMetadata sits in CGNAT (100.64.0.0/10, also Tailscale's
	// range), so only this one address is refused (#17).
	alibabaMetadata = net.ParseIP("100.100.100.200")

	nat64WellKnown = mustCIDR("64:ff9b::/96")
	nat64LocalUse  = mustCIDR("64:ff9b:1::/48")
	// Byte positions of the embedded IPv4 address for each RFC 6052
	// prefix length a 64:ff9b:1::/48 network may use (byte 8 is skipped).
	nat64Positions = [][4]int{{6, 7, 9, 10}, {7, 9, 10, 11}, {9, 10, 11, 12}, {12, 13, 14, 15}}
)

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// blocked reports whether ip is link-local or a cloud metadata address,
// also when reached through NAT64 (#17).
func blocked(ip net.IP) bool {
	if ip.IsLinkLocalUnicast() || ip.Equal(awsIPv6Metadata) || ip.Equal(alibabaMetadata) {
		return true
	}
	ip16 := ip.To16()
	if ip.To4() != nil || ip16 == nil {
		return false
	}
	var positions [][4]int
	switch {
	case nat64WellKnown.Contains(ip16):
		positions = nat64Positions[3:]
	case nat64LocalUse.Contains(ip16):
		positions = nat64Positions
	}
	for _, p := range positions {
		v4 := net.IPv4(ip16[p[0]], ip16[p[1]], ip16[p[2]], ip16[p[3]])
		if v4.IsLinkLocalUnicast() || v4.Equal(alibabaMetadata) {
			return true
		}
	}
	return false
}

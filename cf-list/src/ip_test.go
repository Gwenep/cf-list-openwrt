package main

import (
	"net"
	"testing"
)

func TestIfaceIPv6Prefix(t *testing.T) {
	cases := []struct {
		name   string
		addrs  []net.Addr
		want   string
		wantOK bool
	}{
		{
			name: "取公网地址并掩码成 /64",
			addrs: []net.Addr{
				&net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)},
				&net.IPNet{IP: net.ParseIP("2408:8207:1234:5678::1"), Mask: net.CIDRMask(64, 128)},
			},
			want:   "2408:8207:1234:5678::/64",
			wantOK: true,
		},
		{
			name: "跳过 ULA 和 IPv4",
			addrs: []net.Addr{
				&net.IPNet{IP: net.ParseIP("fd00::1"), Mask: net.CIDRMask(64, 128)},
				&net.IPNet{IP: net.ParseIP("192.168.1.1"), Mask: net.CIDRMask(24, 32)},
			},
			wantOK: false,
		},
		{
			name:   "没有地址",
			addrs:  nil,
			wantOK: false,
		},
	}
	for _, c := range cases {
		got, ok := ifaceIPv6Prefix(c.addrs, 64)
		if ok != c.wantOK || got != c.want {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", c.name, got, ok, c.want, c.wantOK)
		}
	}
}

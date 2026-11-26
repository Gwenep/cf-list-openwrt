package main

import "testing"

func TestParsePosixTZ(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"CST-8", 8 * 3600, true},
		{"UTC0", 0, true},
		{"GMT0", 0, true},
		{"EST5", -5 * 3600, true},
		{"CET-1CEST,M3.5.0,M10.5.0/3", 3600, true},
		{"JST-9", 9 * 3600, true},
		{"XYZ", 0, false},
		{"AB", 0, false},
		{"", 0, false},
	}
	for _, c := range cases {
		got, ok := parsePosixTZ(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parsePosixTZ(%q) = %d,%v; want %d,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestParseOffsetString(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"+0800", 8 * 3600, true},
		{"-0530", -(5*3600 + 30*60), true},
		{"+0000", 0, true},
		{"0800", 0, false},
		{"+08", 0, false},
	}
	for _, c := range cases {
		got, ok := parseOffsetString(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseOffsetString(%q) = %d,%v; want %d,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

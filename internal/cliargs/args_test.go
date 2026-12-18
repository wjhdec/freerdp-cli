package cliargs

import "testing"

func TestConnect(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
		ok   bool
	}{
		{name: "separate value", args: []string{"--connect", "conn_abc"}, want: "conn_abc", ok: true},
		{name: "equals value", args: []string{"--connect=conn_abc"}, want: "conn_abc", ok: true},
		{name: "surrounded by other arguments", args: []string{"-psn_0_1", "--connect", "conn_abc", "extra"}, want: "conn_abc", ok: true},
		{name: "missing value", args: []string{"--connect"}},
		{name: "next flag", args: []string{"--connect", "--version"}},
		{name: "empty value", args: []string{"--connect="}},
		{name: "unrelated", args: []string{"--version"}},
		{name: "no arguments"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Connect(tt.args)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("Connect(%q) = (%q, %v), want (%q, %v)", tt.args, got, ok, tt.want, tt.ok)
			}
		})
	}
}

package hostlist

import (
	"testing"

	"github.com/bkenks/hhs/internal/sshconfig"
)

func TestItemFilterValue(t *testing.T) {
	tests := []struct {
		host sshconfig.Host
		want string
	}{
		{sshconfig.Host{Alias: "bare"}, "bare"},
		{sshconfig.Host{Alias: "web", HostName: "10.0.0.1", User: "deploy", Port: "2222"}, "web 10.0.0.1 deploy"},
	}
	for _, tt := range tests {
		if got := (item{host: tt.host}).FilterValue(); got != tt.want {
			t.Errorf("FilterValue() = %q, want %q", got, tt.want)
		}
	}
}

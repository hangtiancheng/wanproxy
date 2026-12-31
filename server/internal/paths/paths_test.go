package paths

import "testing"

func TestPortOverrides(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("SERVER_PORT", "4211")
	if ServerPort() != 4211 {
		t.Fatal(ServerPort())
	}
	t.Setenv("PORT", "4212")
	if ServerPort() != 4212 {
		t.Fatal(ServerPort())
	}
	for _, bad := range []string{"invalid", "0", "65536", "8311", "4213"} {
		t.Setenv("PORT", bad)
		if ValidatePorts(ServerPort(), 4213) == nil {
			t.Fatal(bad)
		}
	}
}

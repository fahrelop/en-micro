package fleet

import (
	"os/exec"
	"strings"
	"testing"
)

func TestUserDataIsValidBash(t *testing.T) {
	ud, err := UserData(UserDataParams{ControllerURL: "https://ctl.example.com", AgentToken: "ema_x", AgentSHA256: strings.Repeat("a", 64), Hostname: "em-agent-1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"msg-cache-size: ${MSG_MB}m", "rrset-cache-size: ${RRSET_MB}m", "sha256sum", "em-agent-1"} {
		if !strings.Contains(ud, want) {
			t.Errorf("user data missing %q", want)
		}
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	cmd := exec.Command("bash", "-n")
	cmd.Stdin = strings.NewReader(ud)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bash -n: %v\n%s", err, out)
	}
}

package explain

import "testing"

func TestExplainPath(t *testing.T) {
	cases := map[string]string{
		"Deployment":            "kubectl explain deployment.spec",
		"ConfigMap":             "kubectl explain configmap",
		"Secret":                "kubectl explain secret",
		"PersistentVolumeClaim": "kubectl explain pvc.spec",
	}
	for kind, want := range cases {
		cmds := Commands(kind, "ns", "x")
		if cmds[2].Command != want {
			t.Errorf("%s: got %q, want %q", kind, cmds[2].Command, want)
		}
	}
}

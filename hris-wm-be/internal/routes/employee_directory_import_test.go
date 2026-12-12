package routes

import "testing"

func TestResolveImportBranch(t *testing.T) {
	branches := map[string][]string{"jakarta pusat": {"branch-1"}, "bandung": {"branch-2", "branch-3"}}
	for _, tc := range []struct {
		name, wantID string
		wantIssue    bool
	}{
		{" Jakarta Pusat ", "branch-1", false},
		{"JAKARTA PUSAT", "branch-1", false},
		{"Unknown", "", true},
		{"Bandung", "", true},
	} {
		id, issue := resolveImportBranch(branches, tc.name)
		if id != tc.wantID || (issue != "") != tc.wantIssue {
			t.Errorf("%q: got (%q,%q)", tc.name, id, issue)
		}
	}
}

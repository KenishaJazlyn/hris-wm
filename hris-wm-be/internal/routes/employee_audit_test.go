package routes

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestEmployeeAuditChangesMasksPrivateValues(t *testing.T) {
	before := map[string]any{"position": "Staff", "department": "HR"}
	after := map[string]any{"position": "Manager", "department": "HR"}
	oldPrivate := map[string]json.RawMessage{"identity": json.RawMessage(`{"nik":"1234567890123456"}`)}
	newPrivate := map[string]json.RawMessage{"identity": json.RawMessage(`{"nik":"9876543210987654"}`)}
	oldValues, newValues, fields := employeeAuditChanges(before, after, oldPrivate, newPrivate)
	if !reflect.DeepEqual(fields, []string{"identity.nik", "position"}) {
		t.Fatalf("unexpected fields: %v", fields)
	}
	if oldValues["position"] != "Staff" || newValues["position"] != "Manager" {
		t.Fatal("missing employment snapshots")
	}
	if oldValues["identity.nik"] != "[Disamarkan]" || newValues["identity.nik"] != "[Disamarkan]" {
		t.Fatal("private data must be masked")
	}
	if _, exists := oldValues["department"]; exists {
		t.Fatal("unchanged field included")
	}
}

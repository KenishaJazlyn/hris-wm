package routes

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func auditData(raw []byte) map[string]any {
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	return data
}

func auditList(raw []byte) []string {
	values := []string{}
	_ = json.Unmarshal(raw, &values)
	return values
}

func auditValue(data map[string]any, key string) string {
	value, _ := data[key].(string)
	return strings.TrimSpace(value)
}

func auditName(hint string, before, after map[string]any) string {
	for _, name := range []string{auditValue(after, "name"), auditValue(before, "name"), strings.TrimSpace(hint)} {
		if name != "" {
			return name
		}
	}
	return "yang dipilih"
}

func auditStatus(status string) string {
	switch status {
	case "Active":
		return "aktif"
	case "Inactive":
		return "nonaktif"
	default:
		return status
	}
}

func auditChangedFields(before, after map[string]any, fields map[string]string) string {
	changes := []string{}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		oldValue, newValue := auditValue(before, key), auditValue(after, key)
		if oldValue != newValue && newValue != "" {
			changes = append(changes, fmt.Sprintf("%s menjadi %s", fields[key], newValue))
		}
	}
	return strings.Join(changes, ", ")
}

// auditDisplaySummary gives legacy events a readable summary and is also used
// when a new event is written, so the stored summary and API output agree.
func auditDisplaySummary(actor, action, targetType, target, hint string, beforeRaw, afterRaw []byte) string {
	if strings.HasPrefix(action, "manpower.") && strings.Contains(hint, "Manpower Request ") {
		return hint
	}
	if strings.HasPrefix(hint, actor+" ") {
		return hint
	}
	before, after := auditData(beforeRaw), auditData(afterRaw)
	name := auditName(hint, before, after)
	switch action {
	case "auth.login_succeeded":
		return fmt.Sprintf("%s berhasil login.", actor)
	case "auth.login_failed":
		if actor == "System" {
			return "Percobaan login gagal untuk akun tidak dikenal."
		}
		return fmt.Sprintf("Percobaan login %s gagal.", actor)
	case "auth.logout":
		return fmt.Sprintf("%s logout.", actor)
	case "branch.created":
		return fmt.Sprintf("%s membuat branch %s.", actor, name)
	case "branch.updated":
		if oldStatus, newStatus := auditValue(before, "status"), auditValue(after, "status"); oldStatus != "" && oldStatus != newStatus {
			return fmt.Sprintf("%s mengubah status branch %s menjadi %s.", actor, name, auditStatus(newStatus))
		}
		if oldName, newName := auditValue(before, "name"), auditValue(after, "name"); oldName != "" && oldName != newName {
			return fmt.Sprintf("%s mengganti nama branch %s menjadi %s.", actor, oldName, newName)
		}
		return fmt.Sprintf("%s memperbarui branch %s.", actor, name)
	case "division.created":
		return fmt.Sprintf("%s membuat divisi %s.", actor, name)
	case "division.updated":
		if oldStatus, newStatus := auditValue(before, "status"), auditValue(after, "status"); oldStatus != "" && oldStatus != newStatus {
			return fmt.Sprintf("%s mengubah status divisi %s menjadi %s.", actor, name, auditStatus(newStatus))
		}
		return fmt.Sprintf("%s memperbarui divisi %s.", actor, name)
	case "user.created":
		return fmt.Sprintf("%s membuat akun %s (%s).", actor, name, auditValue(after, "email"))
	case "user.updated":
		changes := auditChangedFields(before, after, map[string]string{"name": "nama", "email": "email", "department": "departemen"})
		if auditValue(before, "status") != auditValue(after, "status") {
			changes = strings.Trim(changes+", status menjadi "+auditStatus(auditValue(after, "status")), ", ")
		}
		if auditValue(before, "branchId") != auditValue(after, "branchId") {
			changes = strings.Trim(changes+", cabang penempatan", ", ")
		}
		if changes == "" {
			changes = "data profil"
		}
		return fmt.Sprintf("%s mengubah %s untuk akun %s.", actor, changes, name)
	case "user.status_changed":
		return fmt.Sprintf("%s mengubah status akun %s menjadi %s.", actor, name, auditStatus(auditValue(after, "status")))
	case "user.roles_changed":
		if roles := auditList(afterRaw); len(roles) > 0 {
			return fmt.Sprintf("%s mengatur role akun %s menjadi %s.", actor, name, strings.Join(roles, ", "))
		}
		if strings.TrimSpace(string(afterRaw)) == "[]" {
			return fmt.Sprintf("%s menghapus role tambahan dari akun %s.", actor, name)
		}
		return fmt.Sprintf("%s memperbarui role akun %s.", actor, name)
	case "role.created":
		return fmt.Sprintf("%s membuat role %s.", actor, name)
	case "role.updated":
		if oldName, newName := auditValue(before, "name"), auditValue(after, "name"); newName != "" && oldName != newName {
			return fmt.Sprintf("%s mengganti nama role %s menjadi %s.", actor, oldName, newName)
		}
		return fmt.Sprintf("%s memperbarui deskripsi role %s.", actor, name)
	case "role.permissions_changed":
		return fmt.Sprintf("%s memperbarui izin role %s menjadi %d permission.", actor, name, len(auditList(afterRaw)))
	case "role.users_assigned":
		return fmt.Sprintf("%s memberikan role %s kepada %d pengguna.", actor, name, len(auditList(afterRaw)))
	case "attendance.shift_saved":
		return fmt.Sprintf("%s menyimpan jadwal shift %s.", actor, hint)
	case "attendance.shifts_imported":
		return fmt.Sprintf("%s mengimpor jadwal shift periode %s.", actor, hint)
	case "attendance.shift_published":
		return fmt.Sprintf("%s menerbitkan jadwal shift %s.", actor, hint)
	case "attendance.correction_requested":
		return fmt.Sprintf("%s mengajukan koreksi presensi %s.", actor, hint)
	case "attendance.correction_decided":
		return fmt.Sprintf("%s memutuskan koreksi presensi: %s.", actor, hint)
	case "wegrow.approved", "wegrow.rejected", "wegrow.need_revision":
		return fmt.Sprintf("%s mengubah status aktivitas WeGrow %q menjadi %s.", actor, name, strings.ReplaceAll(strings.TrimPrefix(action, "wegrow."), "_", " "))
	default:
		return fmt.Sprintf("%s memperbarui %s%s.", actor, targetType, auditNote(hint))
	}
}

func auditNote(note string) string {
	if strings.TrimSpace(note) == "" {
		return ""
	}
	return ". Catatan: " + strings.TrimSpace(note)
}

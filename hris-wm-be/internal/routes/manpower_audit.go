package routes

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/segmentio/ksuid"
)

func manpowerChangedFields(before, after manpowerRequest) string {
	changes := []string{}
	valueChange := func(label, value string) string {
		if strings.TrimSpace(value) == "" {
			return label + " dikosongkan"
		}
		return label + " menjadi " + value
	}
	add := func(changed bool, label string) {
		if changed {
			changes = append(changes, label)
		}
	}
	add(before.Position != after.Position, valueChange("posisi", after.Position))
	add(before.Division != after.Division, valueChange("divisi", after.Division))
	add(before.BranchID == nil && after.BranchID != nil || before.BranchID != nil && after.BranchID == nil || before.BranchID != nil && after.BranchID != nil && *before.BranchID != *after.BranchID, "branch")
	add(before.Headcount != after.Headcount, fmt.Sprintf("jumlah kebutuhan menjadi %d", after.Headcount))
	add(before.JobType != after.JobType, valueChange("jenis pekerjaan", after.JobType))
	add(before.Urgency != after.Urgency, valueChange("urgensi", after.Urgency))
	add(before.GoogleMeetEmail != after.GoogleMeetEmail, "email undangan")
	add(before.Reason != after.Reason, "alasan kebutuhan")
	add(before.RequiredQualification != after.RequiredQualification, "kualifikasi wajib")
	add(before.AdditionalQualification != after.AdditionalQualification, "kualifikasi tambahan")
	add(before.Responsibility != after.Responsibility, "tanggung jawab")
	if len(changes) == 0 {
		return "tanpa perubahan isi"
	}
	return strings.Join(changes, ", ")
}

func manpowerAuditSummary(actor, action string, before, after manpowerRequest, note string) string {
	request := fmt.Sprintf("Manpower Request %s", after.RequestNumber)
	if strings.TrimSpace(after.Position) != "" {
		request += " untuk posisi " + after.Position
	}
	var summary string
	switch action {
	case "manpower.draft_created":
		summary = fmt.Sprintf("%s membuat draft %s.", actor, request)
	case "manpower.draft_updated":
		summary = fmt.Sprintf("%s mengubah draft %s: %s.", actor, request, manpowerChangedFields(before, after))
	case "manpower.revision_updated":
		summary = fmt.Sprintf("%s merevisi %s: %s.", actor, request, manpowerChangedFields(before, after))
	case "manpower.submitted":
		summary = fmt.Sprintf("%s mengajukan %s untuk ditinjau.", actor, request)
	case "manpower.resubmitted":
		summary = fmt.Sprintf("%s mengirim ulang revisi %s untuk ditinjau.", actor, request)
	case "manpower.review_started":
		summary = fmt.Sprintf("%s mulai meninjau %s.", actor, request)
	case "manpower.approved":
		summary = fmt.Sprintf("%s menyetujui %s.", actor, request)
	case "manpower.rejected":
		summary = fmt.Sprintf("%s menolak %s.", actor, request)
	case "manpower.revision_requested":
		summary = fmt.Sprintf("%s meminta revisi %s.", actor, request)
	case "manpower.stage_advanced":
		summary = fmt.Sprintf("%s memindahkan %s ke tahap recruitment %s.", actor, request, after.RecruitmentStage)
	case "manpower.held":
		summary = fmt.Sprintf("%s menunda proses recruitment %s.", actor, request)
	case "manpower.continued":
		summary = fmt.Sprintf("%s melanjutkan proses recruitment %s.", actor, request)
	case "manpower.closed":
		summary = fmt.Sprintf("%s menutup proses recruitment %s.", actor, request)
	}
	if strings.TrimSpace(note) != "" {
		summary += " Catatan: " + strings.TrimSpace(note)
	}
	return summary
}

func writeManpowerAudit(ctx context.Context, tx *sql.Tx, actorID, actorName, action string, before, after manpowerRequest, note string) error {
	beforeData, _ := json.Marshal(before)
	afterData, _ := json.Marshal(after)
	if action == "manpower.draft_created" {
		beforeData = nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,$3,'recruitment','manpower_request',$4,$5,$6,$7)`, ksuid.New().String(), actorID, action, after.ID, beforeData, afterData, manpowerAuditSummary(actorName, action, before, after, note))
	return err
}

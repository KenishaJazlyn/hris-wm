package routes

import (
	"fmt"
	"strings"
)

func notificationBody(module, subject, status, actor, note string) string {
	state := map[string]string{
		"Not Yet Reviewed":           "menunggu peninjauan",
		"Not Reviewed Yet":           "menunggu peninjauan",
		"On Progress Hiring":         "disetujui dan masuk proses perekrutan",
		"On Hold":                    "ditunda sementara",
		"Resumed":                    "dilanjutkan kembali ke proses perekrutan",
		"Submitted":                  "telah diajukan",
		"Pending":                    "menunggu peninjauan",
		"Pending verification":       "menunggu verifikasi",
		"Under Review":               "mulai ditinjau",
		"In Review":                  "mulai ditinjau",
		"Need Revision":              "perlu direvisi",
		"Approved":                   "disetujui",
		"Approved · Points credited": "disetujui dan Seeds telah dikreditkan",
		"Rejected":                   "ditolak",
		"Success":                    "berhasil diselesaikan",
		"Closed":                     "ditutup",
		"Completed":                  "selesai",
		"Done":                       "selesai",
		"Hired":                      "berhasil direkrut",
		"Not Selected":               "tidak terpilih",
		"Lolos Seleksi Berkas":       "lolos seleksi berkas",
		"Hiring in Progress":         "masuk proses perekrutan",
		"Menunggu Info":              "menunggu informasi tambahan",
		"Dalam Pembuatan":            "masuk tahap pembuatan",
	}[status]
	if state == "" {
		state = "berstatus " + status
	}
	message := fmt.Sprintf("%s %q %s", module, subject, state)
	if actor != "" {
		message += " oleh " + actor
	}
	message += "."
	if strings.TrimSpace(note) != "" {
		message += " Catatan: " + strings.TrimSpace(note)
	}
	return message
}

func caseKindName(kind string) string {
	switch kind {
	case "loan":
		return "Employee Loan"
	case "legal":
		return "Legal Request"
	case "referral":
		return "Employee Referral"
	default:
		return "Request"
	}
}

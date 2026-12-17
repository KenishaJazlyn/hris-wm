package routes

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

var normalizedDirectoryRecordSections = []string{"family", "emergency", "formal", "informal", "experience", "additional"}

var directoryRecordRequired = map[string][]string{
	"family":     {"name"},
	"emergency":  {"name", "phone"},
	"formal":     {"institution"},
	"informal":   {"name"},
	"experience": {"company"},
	"additional": {"label", "value"},
}

func splitDirectoryProfileRecords(raw json.RawMessage) (json.RawMessage, map[string][]map[string]string, bool, error) {
	personal := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &personal); err != nil {
			return nil, nil, false, err
		}
	}
	var profileExtra map[string]json.RawMessage
	if extraRaw, exists := personal["profileExtra"]; exists {
		if err := json.Unmarshal(extraRaw, &profileExtra); err != nil {
			return nil, nil, false, fmt.Errorf("profileExtra must be an object: %w", err)
		}
	}
	if profileExtra == nil {
		clean, err := json.Marshal(personal)
		return clean, nil, false, err
	}
	records := map[string][]map[string]string{}
	hasRecords := false
	for _, section := range normalizedDirectoryRecordSections {
		sectionRaw, exists := profileExtra[section]
		if !exists {
			continue
		}
		hasRecords = true
		var rows []map[string]string
		if err := json.Unmarshal(sectionRaw, &rows); err != nil {
			return nil, nil, false, fmt.Errorf("%s must be an array of records: %w", section, err)
		}
		if rows == nil {
			rows = []map[string]string{}
		}
		if err := validateDirectoryProfileRecords(section, rows); err != nil {
			return nil, nil, false, err
		}
		records[section] = rows
		delete(profileExtra, section)
	}
	if len(profileExtra) == 0 {
		delete(personal, "profileExtra")
	} else {
		encoded, err := json.Marshal(profileExtra)
		if err != nil {
			return nil, nil, false, err
		}
		personal["profileExtra"] = encoded
	}
	clean, err := json.Marshal(personal)
	return clean, records, hasRecords, err
}

func validateDirectoryProfileRecords(section string, rows []map[string]string) error {
	required, ok := directoryRecordRequired[section]
	if !ok || len(rows) > 100 {
		return fmt.Errorf("data profil %q tidak valid", section)
	}
	for _, row := range rows {
		for _, key := range required {
			if strings.TrimSpace(row[key]) == "" {
				return fmt.Errorf("lengkapi field wajib pada %s", section)
			}
		}
	}
	dateFields := map[string][]string{"family": {"birth"}, "informal": {"date"}, "experience": {"start", "end"}}
	for _, key := range dateFields[section] {
		for _, row := range rows {
			if value := strings.TrimSpace(row[key]); value != "" {
				if _, err := time.Parse("2006-01-02", value); err != nil {
					return fmt.Errorf("tanggal %s pada %s tidak valid", key, section)
				}
			}
		}
	}
	return nil
}

func replaceDirectoryProfileRecords(ctx context.Context, tx *sql.Tx, employeeID, section string, rows []map[string]string) error {
	if err := validateDirectoryProfileRecords(section, rows); err != nil {
		return err
	}
	var deleteSQL string
	switch section {
	case "family":
		deleteSQL = `DELETE FROM employee_family_members WHERE employee_id=$1`
	case "emergency":
		deleteSQL = `DELETE FROM employee_emergency_contacts WHERE employee_id=$1`
	case "formal", "informal":
		deleteSQL = `DELETE FROM employee_educations WHERE employee_id=$1 AND education_type=$2`
	case "experience":
		deleteSQL = `DELETE FROM employee_work_experiences WHERE employee_id=$1`
	case "additional":
		deleteSQL = `DELETE FROM employee_additional_info WHERE employee_id=$1`
	default:
		return fmt.Errorf("data profil %q tidak valid", section)
	}
	if section == "formal" || section == "informal" {
		if _, err := tx.ExecContext(ctx, deleteSQL, employeeID, section); err != nil {
			return err
		}
	} else if _, err := tx.ExecContext(ctx, deleteSQL, employeeID); err != nil {
		return err
	}
	for index, row := range rows {
		var query string
		var args []any
		switch section {
		case "family":
			query = `INSERT INTO employee_family_members(employee_id,full_name,relationship,birthdate,gender,occupation,phone_number,sort_order) VALUES($1,$2,$3,NULLIF($4,'')::date,$5,$6,$7,$8)`
			args = []any{employeeID, strings.TrimSpace(row["name"]), strings.TrimSpace(row["relationship"]), strings.TrimSpace(row["birth"]), strings.TrimSpace(row["gender"]), strings.TrimSpace(row["occupation"]), strings.TrimSpace(row["phone"]), index}
		case "emergency":
			query = `INSERT INTO employee_emergency_contacts(employee_id,contact_name,relationship,phone_number,alternative_phone_number,sort_order) VALUES($1,$2,$3,$4,$5,$6)`
			args = []any{employeeID, strings.TrimSpace(row["name"]), strings.TrimSpace(row["relationship"]), strings.TrimSpace(row["phone"]), strings.TrimSpace(row["alternate"]), index}
		case "formal":
			query = `INSERT INTO employee_educations(employee_id,education_type,institution_name,degree,field_of_study,period,grade,sort_order) VALUES($1,'formal',$2,$3,$4,$5,$6,$7)`
			args = []any{employeeID, strings.TrimSpace(row["institution"]), strings.TrimSpace(row["degree"]), strings.TrimSpace(row["study"]), strings.TrimSpace(row["period"]), strings.TrimSpace(row["grade"]), index}
		case "informal":
			query = `INSERT INTO employee_educations(employee_id,education_type,training_name,organizer,education_date,certificate_reference,sort_order) VALUES($1,'informal',$2,$3,NULLIF($4,'')::date,$5,$6)`
			args = []any{employeeID, strings.TrimSpace(row["name"]), strings.TrimSpace(row["organizer"]), strings.TrimSpace(row["date"]), strings.TrimSpace(row["certificate"]), index}
		case "experience":
			query = `INSERT INTO employee_work_experiences(employee_id,company,job_position,start_date,end_date,description,sort_order) VALUES($1,$2,$3,NULLIF($4,'')::date,NULLIF($5,'')::date,$6,$7)`
			args = []any{employeeID, strings.TrimSpace(row["company"]), strings.TrimSpace(row["position"]), strings.TrimSpace(row["start"]), strings.TrimSpace(row["end"]), strings.TrimSpace(row["description"]), index}
		case "additional":
			query = `INSERT INTO employee_additional_info(employee_id,information_name,information_value,sort_order) VALUES($1,$2,$3,$4)`
			args = []any{employeeID, strings.TrimSpace(row["label"]), strings.TrimSpace(row["value"]), index}
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	return nil
}

func persistDirectoryProfileRecords(ctx context.Context, tx *sql.Tx, employeeID string, records map[string][]map[string]string) error {
	for _, section := range normalizedDirectoryRecordSections {
		rows, exists := records[section]
		if !exists {
			rows = []map[string]string{}
		}
		if err := replaceDirectoryProfileRecords(ctx, tx, employeeID, section, rows); err != nil {
			return err
		}
	}
	return nil
}

func loadDirectoryProfileRecords(ctx context.Context, db *sql.DB, employeeID string) (map[string][]map[string]string, error) {
	return loadDirectoryProfileRecordsFrom(ctx, db, employeeID)
}

func loadDirectoryProfileRecordsTx(ctx context.Context, tx *sql.Tx, employeeID string) (map[string][]map[string]string, error) {
	return loadDirectoryProfileRecordsFrom(ctx, tx, employeeID)
}

type directoryRecordQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadDirectoryProfileRecordsFrom(ctx context.Context, db directoryRecordQueryer, employeeID string) (map[string][]map[string]string, error) {
	records := map[string][]map[string]string{}
	for _, section := range normalizedDirectoryRecordSections {
		records[section] = []map[string]string{}
	}
	queries := []struct {
		section string
		query   string
		keys    []string
	}{
		{"family", `SELECT full_name,relationship,COALESCE(to_char(birthdate,'YYYY-MM-DD'),''),gender,occupation,phone_number FROM employee_family_members WHERE employee_id=$1 ORDER BY sort_order,id`, []string{"name", "relationship", "birth", "gender", "occupation", "phone"}},
		{"emergency", `SELECT contact_name,relationship,phone_number,alternative_phone_number FROM employee_emergency_contacts WHERE employee_id=$1 ORDER BY sort_order,id`, []string{"name", "relationship", "phone", "alternate"}},
		{"formal", `SELECT institution_name,degree,field_of_study,period,grade FROM employee_educations WHERE employee_id=$1 AND education_type='formal' ORDER BY sort_order,id`, []string{"institution", "degree", "study", "period", "grade"}},
		{"informal", `SELECT training_name,organizer,COALESCE(to_char(education_date,'YYYY-MM-DD'),''),certificate_reference FROM employee_educations WHERE employee_id=$1 AND education_type='informal' ORDER BY sort_order,id`, []string{"name", "organizer", "date", "certificate"}},
		{"experience", `SELECT company,job_position,COALESCE(to_char(start_date,'YYYY-MM-DD'),''),COALESCE(to_char(end_date,'YYYY-MM-DD'),''),description FROM employee_work_experiences WHERE employee_id=$1 ORDER BY sort_order,id`, []string{"company", "position", "start", "end", "description"}},
		{"additional", `SELECT information_name,information_value FROM employee_additional_info WHERE employee_id=$1 ORDER BY sort_order,id`, []string{"label", "value"}},
	}
	for _, item := range queries {
		rows, err := db.QueryContext(ctx, item.query, employeeID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			values := make([]string, len(item.keys))
			dest := make([]any, len(values))
			for index := range values {
				dest[index] = &values[index]
			}
			if err = rows.Scan(dest...); err != nil {
				rows.Close()
				return nil, err
			}
			record := make(map[string]string, len(item.keys))
			for index, key := range item.keys {
				record[key] = values[index]
			}
			records[item.section] = append(records[item.section], record)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return records, nil
}

func mergeDirectoryProfileRecords(raw json.RawMessage, records map[string][]map[string]string) (json.RawMessage, error) {
	personal := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &personal); err != nil {
			return nil, err
		}
	}
	extra, _ := personal["profileExtra"].(map[string]any)
	if extra == nil {
		extra = map[string]any{}
	}
	for section, rows := range records {
		extra[section] = rows
	}
	personal["profileExtra"] = extra
	return json.Marshal(personal)
}

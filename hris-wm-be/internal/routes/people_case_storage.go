package routes

import (
	"context"
	"database/sql"
	"time"
)

type caseDB interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func caseDetails(ctx context.Context, db caseDB, kind, id string) (map[string]any, error) {
	d := map[string]any{}
	switch kind {
	case "loan":
		var name, nik, position, division, purpose, plan, consentVersion, consentedBy string
		var hireDate time.Time
		var salary, amount int64
		var tenor, tenure int
		var consent bool
		var consentedAt time.Time
		err := db.QueryRowContext(ctx, `SELECT name,nik,position,division,hire_date,monthly_salary,purpose,amount,tenor_months,payment_plan,consent,consent_version,consented_at,consented_by,tenure_months FROM loan_case_details WHERE case_id=$1`, id).Scan(&name, &nik, &position, &division, &hireDate, &salary, &purpose, &amount, &tenor, &plan, &consent, &consentVersion, &consentedAt, &consentedBy, &tenure)
		if err != nil {
			return nil, err
		}
		d = map[string]any{"name": name, "nik": nik, "position": position, "division": division, "hireDate": hireDate.Format("2006-01-02"), "monthlySalary": salary, "purpose": purpose, "amount": amount, "tenor": tenor, "paymentPlan": plan, "consent": consent, "consentVersion": consentVersion, "consentedAt": consentedAt, "consentedBy": consentedBy, "tenureMonths": tenure}
	case "legal":
		var name, whatsapp, division, email, subject, requestType, description, urgency string
		var complete time.Time
		err := db.QueryRowContext(ctx, `SELECT name,whatsapp,division,email,subject,request_type,description,urgency,complete_info_at FROM legal_case_details WHERE case_id=$1`, id).Scan(&name, &whatsapp, &division, &email, &subject, &requestType, &description, &urgency, &complete)
		if err != nil {
			return nil, err
		}
		d = map[string]any{"name": name, "whatsapp": whatsapp, "division": division, "email": email, "subject": subject, "requestType": requestType, "description": description, "urgency": urgency, "completeInfoAt": complete}
	case "referral":
		var name, position, contact, relationship string
		err := db.QueryRowContext(ctx, `SELECT candidate_name,position,contact,relationship FROM referral_case_details WHERE case_id=$1`, id).Scan(&name, &position, &contact, &relationship)
		if err != nil {
			return nil, err
		}
		d = map[string]any{"candidateName": name, "position": position, "contact": contact, "relationship": relationship}
	}
	return d, nil
}

func saveCaseDetails(ctx context.Context, db caseDB, kind, id string, d map[string]any, update bool) error {
	str := func(k string) string { v, _ := d[k].(string); return v }
	num := func(k string) int64 {
		switch v := d[k].(type) {
		case float64:
			return int64(v)
		case int64:
			return v
		case int:
			return int64(v)
		}
		return 0
	}
	switch kind {
	case "loan":
		hire, _ := time.Parse("2006-01-02", str("hireDate"))
		months := tenureMonths(hire, time.Now().UTC())
		if update {
			_, err := db.ExecContext(ctx, `UPDATE loan_case_details SET name=$2,nik=$3,position=$4,division=$5,hire_date=$6,monthly_salary=$7,purpose=$8,amount=$9,tenor_months=$10,payment_plan=$11,tenure_months=$12 WHERE case_id=$1`, id, str("name"), str("nik"), str("position"), str("division"), hire, num("monthlySalary"), str("purpose"), num("amount"), num("tenor"), str("paymentPlan"), months)
			return err
		}
		_, err := db.ExecContext(ctx, `INSERT INTO loan_case_details(case_id,name,nik,position,division,hire_date,monthly_salary,purpose,amount,tenor_months,payment_plan,consent,consent_version,consented_at,consented_by,tenure_months) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,true,'loan-v1',now(),$12,$13)`, id, str("name"), str("nik"), str("position"), str("division"), hire, num("monthlySalary"), str("purpose"), num("amount"), num("tenor"), str("paymentPlan"), str("consentedBy"), months)
		return err
	case "legal":
		if update {
			_, err := db.ExecContext(ctx, `UPDATE legal_case_details SET complete_info_at=now() WHERE case_id=$1`, id)
			return err
		}
		_, err := db.ExecContext(ctx, `INSERT INTO legal_case_details(case_id,name,whatsapp,division,email,subject,request_type,description,urgency,complete_info_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,now())`, id, str("name"), str("whatsapp"), str("division"), str("email"), str("subject"), str("requestType"), str("description"), str("urgency"))
		return err
	case "referral":
		_, err := db.ExecContext(ctx, `INSERT INTO referral_case_details(case_id,candidate_name,position,contact,relationship) VALUES($1,$2,$3,$4,$5)`, id, str("candidateName"), str("position"), str("contact"), str("relationship"))
		return err
	}
	return nil
}

func tenureMonths(hire, now time.Time) int {
	m := (now.Year()-hire.Year())*12 + int(now.Month()-hire.Month())
	if now.Day() < hire.Day() {
		m--
	}
	if m < 0 {
		return 0
	}
	return m
}

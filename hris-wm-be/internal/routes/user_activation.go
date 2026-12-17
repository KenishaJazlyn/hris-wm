package routes

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"golang.org/x/crypto/bcrypt"
	"hris-wm-be/internal/auth"
)

func activationMailConfig() (host, port, user, password, from string, err error) {
	host = os.Getenv("SMTP_HOST")
	port = os.Getenv("SMTP_PORT")
	user = os.Getenv("SMTP_USER")
	password = os.Getenv("SMTP_PASSWORD")
	from = os.Getenv("SMTP_FROM")
	missing := make([]string, 0, 5)
	for _, item := range []struct{ key, value string }{
		{"SMTP_HOST", host},
		{"SMTP_PORT", port},
		{"SMTP_USER", user},
		{"SMTP_PASSWORD", password},
		{"SMTP_FROM", from},
	} {
		if strings.TrimSpace(item.value) == "" {
			missing = append(missing, item.key)
		}
	}
	if len(missing) > 0 {
		err = fmt.Errorf("konfigurasi email belum lengkap; variabel kosong: %s", strings.Join(missing, ", "))
		return
	}
	if address, e := mail.ParseAddress(from); e != nil || address.Address != from {
		err = fmt.Errorf("SMTP_FROM tidak valid")
	}
	return
}

func temporaryPassword() (string, error) {
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func sendActivationMail(address, name, password string) error {
	host, port, user, secret, from, err := activationMailConfig()
	if err != nil {
		return err
	}
	if recipient, e := mail.ParseAddress(address); e != nil || recipient.Address != address {
		return fmt.Errorf("email tujuan tidak valid")
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return fmt.Errorf("server SMTP tidak mendukung TLS")
	}
	if err = client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if err = client.Auth(smtp.PlainAuth("", user, secret, host)); err != nil {
		return err
	}
	if err = client.Mail(from); err != nil {
		return err
	}
	if err = client.Rcpt(address); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	message := "From: " + from + "\r\nTo: " + address + "\r\nSubject: Akses awal People Space\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nHalo " + strings.NewReplacer("\n", " ", "\r", " ").Replace(name) + ",\r\n\r\nAkun People Space Anda sudah dibuat.\r\nPassword sementara: " + password + "\r\n\r\nMasuk menggunakan email perusahaan, lalu buat password baru. Password sementara berlaku 24 jam. Setelah berhasil mengganti password, masuk kembali dengan password baru.\r\n"
	if _, err = w.Write([]byte(message)); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func eligibleUserEmployees(c *gin.Context, a *auth.Service) {
	if c.Query("countOnly") == "true" {
		var count int
		err := a.DB.QueryRowContext(c, `SELECT count(*) FROM employee_directory d WHERE d.employment_status='Active' AND d.deleted_at IS NULL AND d.linked_user_id IS NULL AND d.email<>'' AND NOT EXISTS(SELECT 1 FROM users u WHERE lower(u.email)=lower(d.email))`).Scan(&count)
		if err != nil {
			writeError(c, err)
			return
		}
		ok(c, gin.H{"count": count})
		return
	}
	q := "%" + strings.ToLower(strings.TrimSpace(c.Query("q"))) + "%"
	rows, err := a.DB.QueryContext(c, `SELECT d.id,d.full_name,d.email,d.department,d.branch_id FROM employee_directory d WHERE d.employment_status='Active' AND d.deleted_at IS NULL AND d.linked_user_id IS NULL AND d.email<>'' AND NOT EXISTS(SELECT 1 FROM users u WHERE lower(u.email)=lower(d.email)) AND (lower(d.full_name) LIKE $1 OR lower(d.email) LIKE $1 OR lower(d.employee_code) LIKE $1) ORDER BY d.full_name LIMIT 100`, q)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, name, email, department string
		var branch sql.NullString
		if err = rows.Scan(&id, &name, &email, &department, &branch); err != nil {
			writeError(c, err)
			return
		}
		items = append(items, gin.H{"id": id, "name": name, "email": email, "department": department, "branchId": branch.String})
	}
	if err = rows.Err(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, items)
}

func createUserFromDirectory(c *gin.Context, a *auth.Service) {
	if _, _, _, _, _, err := activationMailConfig(); err != nil {
		fail(c, 503, "Layanan email belum dikonfigurasi.")
		return
	}
	var p struct {
		EmployeeID string   `json:"employeeId"`
		Roles      []string `json:"roles"`
	}
	if !bind(c, &p) {
		return
	}
	if p.EmployeeID == "" {
		fail(c, 400, "Pilih karyawan dari Employee Directory.")
		return
	}
	password, err := temporaryPassword()
	if err != nil {
		writeError(c, err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		writeError(c, err)
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var name, email, department string
	var branch sql.NullString
	var linked sql.NullString
	err = tx.QueryRowContext(c, `SELECT full_name,email,department,branch_id,linked_user_id FROM employee_directory WHERE id=$1 AND employment_status='Active' AND deleted_at IS NULL FOR UPDATE`, p.EmployeeID).Scan(&name, &email, &department, &branch, &linked)
	if err == sql.ErrNoRows {
		fail(c, 404, "Karyawan aktif tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if linked.Valid {
		fail(c, 409, "Karyawan sudah memiliki akun.")
		return
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if address, e := mail.ParseAddress(email); e != nil || address.Address != email {
		fail(c, 400, "Email perusahaan karyawan tidak valid.")
		return
	}
	id := ksuid.New().String()
	var branchID any
	if branch.Valid {
		branchID = branch.String
	}
	if _, err = tx.ExecContext(c, `INSERT INTO users(id,name,email,department,branch_id,status,activation_status) VALUES($1,$2,$3,$4,$5,'Inactive','pending')`, id, name, email, department, branchID); err != nil {
		fail(c, 409, "Email perusahaan sudah dipakai akun lain.")
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO user_auth(user_id,password_hash,must_change_password,temporary_expires_at) VALUES($1,$2,true,now()+interval '24 hours')`, id, string(hash)); err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO user_roles(user_id,role_id) SELECT $1,id FROM roles WHERE role_key='employee'`, id); err != nil {
		writeError(c, err)
		return
	}
	if err = assignRolesTx(c, tx, id, p.Roles); err != nil {
		fail(c, 400, err.Error())
		return
	}
	if _, err = tx.ExecContext(c, `UPDATE employee_directory SET linked_user_id=$2,updated_at=now() WHERE id=$1`, p.EmployeeID, id); err != nil {
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'user.created','system_admin','user',$3,$4)`, ksuid.New().String(), actor.ID, id, fmt.Sprintf("%s membuat akun %s (%s).", actor.Name, name, email)); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	delivery := deliverTemporaryPassword(c, a.DB, id, name, email, password, actor.ID)
	user, err := scanAdminUser(c, a, id)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(201, envelope{201, "Created", gin.H{"user": user, "activationStatus": delivery}, nil})
}

func deliverTemporaryPassword(ctx context.Context, db *sql.DB, userID, name, email, password, actorID string) string {
	delivery := "sent"
	accountStatus := "Active"
	if err := sendActivationMail(email, name, password); err != nil {
		delivery = "failed"
		accountStatus = "Inactive"
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "pending"
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE users SET activation_status=$2,status=$3,updated_at=now() WHERE id=$1`, userID, delivery, accountStatus); err != nil {
		return "pending"
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,$3,'system_admin','user',$4,$5)`, ksuid.New().String(), actorID, "user.activation_"+delivery, userID, email); err != nil {
		return "pending"
	}
	if err = tx.Commit(); err != nil {
		return "pending"
	}
	return delivery
}

func resendUserActivation(c *gin.Context, a *auth.Service) {
	id := c.Param("id")
	var name, email, status string
	err := a.DB.QueryRowContext(c, `SELECT name,email,status FROM users WHERE id=$1 AND system_managed=false`, id).Scan(&name, &email, &status)
	if err == sql.ErrNoRows {
		fail(c, 404, "User tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if _, _, _, _, _, err := activationMailConfig(); err != nil {
		fail(c, 503, "Layanan email belum dikonfigurasi.")
		return
	}
	password, err := temporaryPassword()
	if err != nil {
		writeError(c, err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		writeError(c, err)
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	// Lock the account and auth record so concurrent reset submissions cannot
	// leave more than one temporary credential valid.
	var lockedID string
	if err = tx.QueryRowContext(c, `SELECT u.id FROM users u JOIN user_auth a ON a.user_id=u.id WHERE u.id=$1 AND u.system_managed=false FOR UPDATE OF u,a`, id).Scan(&lockedID); err == sql.ErrNoRows {
		fail(c, 404, "User tidak ditemukan.")
		return
	} else if err != nil {
		writeError(c, err)
		return
	}
	result, err := tx.ExecContext(c, `UPDATE user_auth SET password_hash=$2,must_change_password=true,temporary_expires_at=now()+interval '24 hours',updated_at=now() WHERE user_id=$1`, id, string(hash))
	if err != nil {
		writeError(c, err)
		return
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		fail(c, 404, "User tidak ditemukan.")
		return
	}
	if _, err = tx.ExecContext(c, `UPDATE users SET activation_status='pending',updated_at=now() WHERE id=$1`, id); err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `DELETE FROM sessions WHERE user_id=$1`, id); err != nil {
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'user.password_reset_requested','system_admin','user',$3,$4)`, ksuid.New().String(), actor.ID, id, fmt.Sprintf("Password reset diminta untuk %s (%s).", name, email)); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	delivery := deliverResetPassword(c, a.DB, id, name, email, password, actor.ID)
	ok(c, gin.H{"deliveryStatus": delivery})
}

func deliverResetPassword(ctx context.Context, db *sql.DB, userID, name, email, password, actorID string) string {
	delivery := "sent"
	if err := sendActivationMail(email, name, password); err != nil {
		delivery = "failed"
	}
	_, err := db.ExecContext(ctx, `UPDATE users SET activation_status=$2,updated_at=now() WHERE id=$1`, userID, delivery)
	if err != nil {
		return "pending"
	}
	action := "user.password_reset_delivery_" + delivery
	if _, err = db.ExecContext(ctx, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,$3,'system_admin','user',$4,$5)`, ksuid.New().String(), actorID, action, userID, fmt.Sprintf("Pengiriman credential reset ke %s.", email)); err != nil {
		return "pending"
	}
	return delivery
}

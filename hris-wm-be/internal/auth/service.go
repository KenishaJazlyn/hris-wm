package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/segmentio/ksuid"
	"golang.org/x/crypto/bcrypt"
	"hris-wm-be/internal/storage"
)

const AccessTTL = 15 * time.Minute
const RefreshTTL = 7 * 24 * time.Hour
const issuer = "hris-wm"

type Service struct {
	DB      *sql.DB
	Secret  []byte
	Now     func() time.Time
	Storage *storage.Store
}
type Claims struct {
	Kind    string `json:"kind"`
	Session string `json:"session"`
	jwt.RegisteredClaims
}
type User struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	Department  string   `json:"department"`
	BranchID    *string  `json:"branchId"`
	Status      string   `json:"status"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
}
type Tokens struct {
	AccessToken      string `json:"accessToken"`
	RefreshToken     string `json:"refreshToken"`
	AccessExpiresIn  int    `json:"accessExpiresIn"`
	RefreshExpiresIn int    `json:"refreshExpiresIn"`
	User             User   `json:"user"`
}
type APIError struct {
	Status  int
	Message string
}

func (e APIError) Error() string { return e.Message }
func New(db *sql.DB, secret string) *Service {
	return &Service{DB: db, Secret: []byte(secret), Now: time.Now}
}
func hash(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func randomID() (string, error) {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	return hex.EncodeToString(b[:]), nil
}

func (s *Service) token(userID, session, kind string, ttl time.Duration) (string, string, error) {
	issued := s.Now()
	jti, err := randomID()
	if err != nil {
		return "", "", err
	}
	c := Claims{Kind: kind, Session: session, RegisteredClaims: jwt.RegisteredClaims{Subject: userID, Issuer: issuer, ID: jti, IssuedAt: jwt.NewNumericDate(issued), ExpiresAt: jwt.NewNumericDate(issued.Add(ttl))}}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.Secret)
	return raw, jti, err
}
func (s *Service) parse(raw, kind string) (*Claims, error) {
	c := &Claims{}
	t, err := jwt.ParseWithClaims(raw, c, func(t *jwt.Token) (any, error) { return s.Secret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithExpirationRequired())
	if err != nil || t == nil || !t.Valid || c.Kind != kind || c.Subject == "" || c.Session == "" || c.ID == "" {
		return nil, APIError{401, "Silakan login kembali."}
	}
	return c, nil
}
func (s *Service) issue(userID, session string) (Tokens, string, error) {
	a, _, err := s.token(userID, session, "access", AccessTTL)
	if err != nil {
		return Tokens{}, "", err
	}
	r, jti, err := s.token(userID, session, "refresh", RefreshTTL)
	if err != nil {
		return Tokens{}, "", err
	}
	u, err := s.loadUser(context.Background(), userID)
	if err != nil {
		return Tokens{}, "", err
	}
	return Tokens{AccessToken: a, RefreshToken: r, AccessExpiresIn: int(AccessTTL.Seconds()), RefreshExpiresIn: int(RefreshTTL.Seconds()), User: u}, jti, nil
}
func (s *Service) loadUser(ctx context.Context, id string) (User, error) {
	u := User{Roles: []string{}, Permissions: []string{}}
	err := s.DB.QueryRowContext(ctx, `SELECT id,name,email,COALESCE(department,''),branch_id,status FROM users WHERE id=$1`, id).Scan(&u.ID, &u.Name, &u.Email, &u.Department, &u.BranchID, &u.Status)
	if err != nil {
		return u, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT r.role_key FROM roles r JOIN user_roles ur ON ur.role_id=r.id WHERE ur.user_id=$1 ORDER BY r.role_key`, id)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return u, err
		}
		u.Roles = append(u.Roles, v)
	}
	if err = rows.Err(); err != nil {
		return u, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT DISTINCT p.permission_key FROM permissions p JOIN role_permissions rp ON rp.permission_id=p.id JOIN user_roles ur ON ur.role_id=rp.role_id WHERE ur.user_id=$1 ORDER BY p.permission_key`, id)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return u, err
		}
		u.Permissions = append(u.Permissions, v)
	}
	return u, rows.Err()
}
func (s *Service) Login(ctx context.Context, email, password string) (Tokens, error) {
	if len(email) > 254 || len(password) > 72 || strings.TrimSpace(email) == "" || password == "" {
		return Tokens{}, APIError{401, "Email atau password tidak sesuai."}
	}
	var id, encoded, status string
	err := s.DB.QueryRowContext(ctx, `SELECT u.id,a.password_hash,u.status FROM users u JOIN user_auth a ON a.user_id=u.id WHERE lower(u.email)=lower($1)`, strings.TrimSpace(email)).Scan(&id, &encoded, &status)
	if err != nil || status != "Active" || bcrypt.CompareHashAndPassword([]byte(encoded), []byte(password)) != nil {
		if err != nil {
			_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$7EqJtq98hPqEX7fNZaFWoOHiMuETRGoiQIPFsSbGhxo5zzZtiQIYG"), []byte(password))
		}
		return Tokens{}, APIError{401, "Email atau password tidak sesuai."}
	}
	session, err := ksuid.NewRandom()
	if err != nil {
		return Tokens{}, err
	}
	tokens, jti, err := s.issue(id, session.String())
	if err != nil {
		return Tokens{}, err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO sessions(user_id,session_id,refresh_jti_hash,expires_at,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$5) ON CONFLICT(user_id) DO UPDATE SET session_id=EXCLUDED.session_id,refresh_jti_hash=EXCLUDED.refresh_jti_hash,expires_at=EXCLUDED.expires_at,created_at=EXCLUDED.created_at,updated_at=EXCLUDED.updated_at`, id, session.String(), hash(jti), s.Now().Add(RefreshTTL), s.Now())
	if err != nil {
		return Tokens{}, err
	}
	return tokens, nil
}
func (s *Service) Refresh(ctx context.Context, raw string) (Tokens, error) {
	c, err := s.parse(raw, "refresh")
	if err != nil {
		return Tokens{}, err
	}
	session, err := ksuid.NewRandom()
	if err != nil {
		return Tokens{}, err
	}
	tokens, jti, err := s.issue(c.Subject, session.String())
	if err != nil {
		return Tokens{}, err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE sessions SET session_id=$1,refresh_jti_hash=$2,expires_at=$3,updated_at=$4 WHERE user_id=$5 AND session_id=$6 AND refresh_jti_hash=$7 AND expires_at>$4 AND EXISTS(SELECT 1 FROM users WHERE id=$5 AND status='Active')`, session.String(), hash(jti), s.Now().Add(RefreshTTL), s.Now(), c.Subject, c.Session, hash(c.ID))
	if err != nil {
		return Tokens{}, err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return Tokens{}, APIError{401, "Silakan login kembali."}
	}
	return tokens, nil
}
func (s *Service) Logout(ctx context.Context, raw string) error {
	c, err := s.parse(raw, "refresh")
	if err != nil {
		return nil
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=$1 AND session_id=$2 AND refresh_jti_hash=$3`, c.Subject, c.Session, hash(c.ID))
	return err
}
func (s *Service) Verify(ctx context.Context, raw string) (User, error) {
	c, err := s.parse(raw, "access")
	if err != nil {
		return User{}, err
	}
	var ok bool
	err = s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.user_id=$1 AND s.session_id=$2 AND s.expires_at>$3 AND u.status='Active')`, c.Subject, c.Session, s.Now()).Scan(&ok)
	if err != nil {
		return User{}, err
	}
	if !ok {
		return User{}, APIError{401, "Silakan login kembali."}
	}
	return s.loadUser(ctx, c.Subject)
}
func (s *Service) UserFromID(ctx context.Context, id string) (User, error) {
	return s.loadUser(ctx, id)
}
func (s *Service) Can(u User, p string) bool {
	for _, v := range u.Permissions {
		if v == p {
			return true
		}
	}
	return false
}
func (s *Service) TokenFrom(raw string) string {
	return strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
}
func (s *Service) Health(ctx context.Context) error { return s.DB.PingContext(ctx) }
func Bootstrap(ctx context.Context, db *sql.DB, email, name, password string) error {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(name) == "" || len(password) < 12 || len(password) > 72 {
		return errors.New("provide valid ADMIN_EMAIL, ADMIN_NAME and ADMIN_PASSWORD (12-72 bytes)")
	}
	var id string
	err := db.QueryRowContext(ctx, `SELECT id FROM users WHERE lower(email)=lower($1)`, strings.TrimSpace(email)).Scan(&id)
	if err == nil {
		return fmt.Errorf("admin account already exists; bootstrap will not modify it")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	id = ksuid.New().String()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO users(id,name,email,status,system_managed,created_at,updated_at) VALUES($1,$2,lower($3),'Active',true,now(),now())`, id, strings.TrimSpace(name), strings.TrimSpace(email)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO user_auth(user_id,password_hash) VALUES($1,$2)`, id, string(hash)); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO user_roles(user_id,role_id,assigned_at) SELECT $1,id,now() FROM roles WHERE role_key='superadmin'`, id)
	if err != nil {
		return err
	}
	count, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("protected Superadmin role is missing; apply migrations first")
	}
	return tx.Commit()
}

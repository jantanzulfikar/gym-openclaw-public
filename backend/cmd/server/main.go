package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
)

type app struct {
	db            *sql.DB
	adminUser     string
	adminPass     string
	jwtSecret     []byte
	corsOrigins   map[string]bool
	sheetsWebhook string
}

type member struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Phone     string    `json:"phone"`
	Email     string    `json:"email"`
	Camp      string    `json:"camp"`
	Program   string    `json:"program"`
	Programs  []string  `json:"programs"`
	Belt      string    `json:"belt"`
	CreatedAt time.Time `json:"created_at"`
}

type checkin struct {
	ID        string    `json:"id"`
	MemberID  string    `json:"member_id"`
	Name      string    `json:"name"`
	Phone     string    `json:"phone"`
	Program   string    `json:"program"`
	CheckinAt time.Time `json:"checkin_at"`
}

type billingRecord struct {
	MemberID       string   `json:"member_id"`
	Name           string   `json:"name"`
	Phone          string   `json:"phone"`
	Email          string   `json:"email"`
	Program        string   `json:"program"`
	Programs       []string `json:"programs"`
	MembershipType string   `json:"membership_type"`
	StartDate      string   `json:"start_date"`
	EndDate        string   `json:"end_date"`
	Status         string   `json:"status"`
	DaysLeft       *int     `json:"days_left"`
}

func main() {
	cfg := loadConfig()

	db, err := sql.Open("pgx", cfg.databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := waitForDB(ctx, db); err != nil {
		log.Fatal(err)
	}
	if err := migrate(ctx, db, cfg.migrationsDir); err != nil {
		log.Fatal(err)
	}

	a := &app{
		db:            db,
		adminUser:     cfg.adminUser,
		adminPass:     cfg.adminPass,
		jwtSecret:     []byte(cfg.jwtSecret),
		corsOrigins:   cfg.corsOrigins,
		sheetsWebhook: cfg.sheetsWebhook,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("POST /api/admin/login", a.handleAdminLogin)
	mux.Handle("GET /api/admin/dashboard", a.auth(http.HandlerFunc(a.handleDashboard)))
	mux.Handle("GET /api/admin/members", a.auth(http.HandlerFunc(a.handleListMembers)))
	mux.Handle("POST /api/admin/members", a.auth(http.HandlerFunc(a.handleCreateMember)))
	mux.Handle("PUT /api/admin/members/{id}", a.auth(http.HandlerFunc(a.handleUpdateMember)))
	mux.Handle("GET /api/admin/checkins", a.auth(http.HandlerFunc(a.handleListCheckins)))
	mux.Handle("GET /api/admin/billing", a.auth(http.HandlerFunc(a.handleListBilling)))
	mux.Handle("PUT /api/admin/billing/{id}", a.auth(http.HandlerFunc(a.handleUpsertBilling)))
	mux.HandleFunc("POST /api/members/verify", a.handleVerifyMember)
	mux.HandleFunc("POST /api/checkins", a.handleCreateCheckin)

	server := &http.Server{
		Addr:              cfg.addr,
		Handler:           a.cors(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("gym-checkin API listening on %s", cfg.addr)
	log.Fatal(server.ListenAndServe())
}

type config struct {
	addr          string
	databaseURL   string
	adminUser     string
	adminPass     string
	jwtSecret     string
	corsOrigins   map[string]bool
	sheetsWebhook string
	migrationsDir string
}

func loadConfig() config {
	cors := map[string]bool{}
	for _, origin := range strings.Split(env("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173"), ",") {
		origin = strings.TrimSpace(origin)
		if origin != "" {
			cors[origin] = true
		}
	}

	return config{
		addr:          env("ADDR", ":8080"),
		databaseURL:   env("DATABASE_URL", "postgres://gym:gym@localhost:5432/gym_checkin?sslmode=disable"),
		adminUser:     env("ADMIN_USERNAME", "admin"),
		adminPass:     env("ADMIN_PASSWORD", "change-me"),
		jwtSecret:     env("JWT_SECRET", "change-this-secret"),
		corsOrigins:   cors,
		sheetsWebhook: os.Getenv("SHEETS_WEBHOOK_URL"),
		migrationsDir: env("MIGRATIONS_DIR", "migrations"),
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func migrate(ctx context.Context, db *sql.DB, migrationsDir string) error {
	if _, err := db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version TEXT PRIMARY KEY,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`); err != nil {
		return err
	}

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		applied, err := migrationApplied(ctx, db, entry.Name())
		if err != nil {
			return err
		}
		if applied {
			continue
		}
		if err := applyMigration(ctx, db, migrationsDir, entry.Name()); err != nil {
			return err
		}
	}

	return nil
}

func migrationApplied(ctx context.Context, db *sql.DB, version string) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&exists)
	return exists, err
}

func applyMigration(ctx context.Context, db *sql.DB, migrationsDir, version string) error {
	path := filepath.Join(migrationsDir, version)
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return fmt.Errorf("apply migration %s: %w", version, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version); err != nil {
		return err
	}
	return tx.Commit()
}

func waitForDB(ctx context.Context, db *sql.DB) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		if err := db.PingContext(ctx); err == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (a *app) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *app) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return
	}
	if req.Username != a.adminUser || req.Password != a.adminPass {
		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	token := a.signToken(req.Username, time.Now().Add(12*time.Hour))
	writeJSON(w, http.StatusOK, map[string]any{"token": token})
}

func (a *app) handleDashboard(w http.ResponseWriter, r *http.Request) {
	var totalMembers int
	var todayCheckins int
	var weekCheckins int

	if err := a.db.QueryRowContext(r.Context(), `SELECT count(*) FROM members`).Scan(&totalMembers); err != nil {
		writeError(w, http.StatusInternalServerError, "dashboard_total_members_failed")
		return
	}
	if err := a.db.QueryRowContext(r.Context(), `SELECT count(*) FROM checkins WHERE checkin_at::date = now()::date`).Scan(&todayCheckins); err != nil {
		writeError(w, http.StatusInternalServerError, "dashboard_today_failed")
		return
	}
	if err := a.db.QueryRowContext(r.Context(), `SELECT count(*) FROM checkins WHERE checkin_at >= date_trunc('week', now())`).Scan(&weekCheckins); err != nil {
		writeError(w, http.StatusInternalServerError, "dashboard_week_failed")
		return
	}

	rows, err := a.db.QueryContext(r.Context(), `
SELECT program, count(*)
FROM checkins
WHERE checkin_at >= date_trunc('week', now())
GROUP BY program
ORDER BY program
`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "dashboard_programs_failed")
		return
	}
	defer rows.Close()

	byProgram := []map[string]any{}
	for rows.Next() {
		var program string
		var count int
		if err := rows.Scan(&program, &count); err != nil {
			writeError(w, http.StatusInternalServerError, "dashboard_program_scan_failed")
			return
		}
		byProgram = append(byProgram, map[string]any{"program": program, "count": count})
	}

	dayRows, err := a.db.QueryContext(r.Context(), `
SELECT to_char(day::date, 'Dy') AS label, COALESCE(count(c.id), 0) AS count
FROM generate_series(date_trunc('week', now())::date, date_trunc('week', now())::date + interval '6 days', interval '1 day') AS day
LEFT JOIN checkins c ON c.checkin_at::date = day::date
GROUP BY day
ORDER BY day
`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "dashboard_days_failed")
		return
	}
	defer dayRows.Close()

	byDay := []map[string]any{}
	for dayRows.Next() {
		var label string
		var count int
		if err := dayRows.Scan(&label, &count); err != nil {
			writeError(w, http.StatusInternalServerError, "dashboard_day_scan_failed")
			return
		}
		byDay = append(byDay, map[string]any{"label": strings.TrimSpace(label), "count": count})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total_members":  totalMembers,
		"today_checkins": todayCheckins,
		"week_checkins":  weekCheckins,
		"by_program":     byProgram,
		"by_day":         byDay,
	})
}

func (a *app) handleCreateMember(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string   `json:"name"`
		Phone    string   `json:"phone"`
		Email    string   `json:"email"`
		Camp     string   `json:"camp"`
		Program  string   `json:"program"`
		Programs []string `json:"programs"`
		Belt     string   `json:"belt"`
		Password string   `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Email = strings.TrimSpace(req.Email)
	req.Camp = strings.TrimSpace(req.Camp)
	programs := normalizePrograms(req.Programs, req.Program)
	req.Program = strings.Join(programs, ",")
	req.Belt = strings.TrimSpace(req.Belt)
	if !hasProgram(programs, "BJJ") {
		req.Belt = ""
	}

	if req.Name == "" || req.Phone == "" || req.Camp == "" || len(programs) == 0 || len(req.Password) < 4 {
		writeError(w, http.StatusBadRequest, "invalid_member")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "password_hash_failed")
		return
	}

	m := member{
		ID:       newID(),
		Name:     req.Name,
		Phone:    req.Phone,
		Email:    req.Email,
		Camp:     req.Camp,
		Program:  req.Program,
		Programs: programs,
		Belt:     req.Belt,
	}

	var created time.Time
	err = a.db.QueryRowContext(r.Context(), `
INSERT INTO members (id, name, phone, email, camp, program, belt, password_hash)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING created_at
`, m.ID, m.Name, m.Phone, m.Email, m.Camp, m.Program, m.Belt, string(hash)).Scan(&created)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			writeError(w, http.StatusConflict, "phone_already_registered")
			return
		}
		writeError(w, http.StatusInternalServerError, "member_create_failed")
		return
	}
	m.CreatedAt = created
	go a.syncSheet("member", m)
	writeJSON(w, http.StatusCreated, m)
}

func (a *app) handleUpdateMember(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "invalid_member_id")
		return
	}

	var req struct {
		Name     string   `json:"name"`
		Phone    string   `json:"phone"`
		Email    string   `json:"email"`
		Camp     string   `json:"camp"`
		Program  string   `json:"program"`
		Programs []string `json:"programs"`
		Belt     string   `json:"belt"`
		Password string   `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Email = strings.TrimSpace(req.Email)
	req.Camp = strings.TrimSpace(req.Camp)
	programs := normalizePrograms(req.Programs, req.Program)
	programValue := strings.Join(programs, ",")
	req.Belt = strings.TrimSpace(req.Belt)
	if !hasProgram(programs, "BJJ") {
		req.Belt = ""
	}
	if req.Name == "" || req.Phone == "" || req.Camp == "" || len(programs) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_member")
		return
	}

	var row *sql.Row
	if req.Password != "" {
		if len(req.Password) < 4 {
			writeError(w, http.StatusBadRequest, "invalid_password")
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "password_hash_failed")
			return
		}
		row = a.db.QueryRowContext(r.Context(), `
UPDATE members
SET name = $1, phone = $2, email = $3, camp = $4, program = $5, belt = $6, password_hash = $7
WHERE id = $8
RETURNING id, name, phone, email, camp, program, belt, created_at
`, req.Name, req.Phone, req.Email, req.Camp, programValue, req.Belt, string(hash), id)
	} else {
		row = a.db.QueryRowContext(r.Context(), `
UPDATE members
SET name = $1, phone = $2, email = $3, camp = $4, program = $5, belt = $6
WHERE id = $7
RETURNING id, name, phone, email, camp, program, belt, created_at
`, req.Name, req.Phone, req.Email, req.Camp, programValue, req.Belt, id)
	}

	var m member
	if err := row.Scan(&m.ID, &m.Name, &m.Phone, &m.Email, &m.Camp, &m.Program, &m.Belt, &m.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "member_not_found")
			return
		}
		if strings.Contains(err.Error(), "duplicate key") {
			writeError(w, http.StatusConflict, "phone_already_registered")
			return
		}
		writeError(w, http.StatusInternalServerError, "member_update_failed")
		return
	}
	m.Programs = splitPrograms(m.Program)
	writeJSON(w, http.StatusOK, m)
}

func (a *app) handleListMembers(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.QueryContext(r.Context(), `
SELECT id, name, phone, email, camp, program, belt, created_at
FROM members
ORDER BY created_at DESC
`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "member_list_failed")
		return
	}
	defer rows.Close()

	members := []member{}
	for rows.Next() {
		var m member
		if err := rows.Scan(&m.ID, &m.Name, &m.Phone, &m.Email, &m.Camp, &m.Program, &m.Belt, &m.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "member_scan_failed")
			return
		}
		m.Programs = splitPrograms(m.Program)
		members = append(members, m)
	}
	writeJSON(w, http.StatusOK, members)
}

func (a *app) handleVerifyMember(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return
	}
	req.Phone = strings.TrimSpace(req.Phone)
	if req.Phone == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid_member")
		return
	}

	m, passwordHash, err := a.findMemberByPhone(r.Context(), req.Phone)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid_member_or_password")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "member_lookup_failed")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)) != nil {
		writeError(w, http.StatusUnauthorized, "invalid_member_or_password")
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (a *app) handleCreateCheckin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
		Program  string `json:"program"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	req.Phone = strings.TrimSpace(req.Phone)
	req.Program = normalizeProgram(req.Program)
	if req.Phone == "" || req.Password == "" || req.Program == "" {
		writeError(w, http.StatusBadRequest, "invalid_checkin")
		return
	}

	m, passwordHash, err := a.findMemberByPhone(r.Context(), req.Phone)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid_member_or_password")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "member_lookup_failed")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)) != nil {
		writeError(w, http.StatusUnauthorized, "invalid_member_or_password")
		return
	}
	if !hasProgram(m.Programs, req.Program) {
		writeError(w, http.StatusBadRequest, "program_not_registered")
		return
	}

	var existing time.Time
	err = a.db.QueryRowContext(r.Context(), `
SELECT checkin_at
FROM checkins
WHERE member_id = $1 AND program = $2 AND checkin_at::date = now()::date
ORDER BY checkin_at ASC
LIMIT 1
`, m.ID, req.Program).Scan(&existing)
	if err == nil {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":      "already_checked_in",
			"name":       m.Name,
			"program":    req.Program,
			"checkin_at": existing,
		})
		return
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "checkin_lookup_failed")
		return
	}

	c := checkin{
		ID:       newID(),
		MemberID: m.ID,
		Name:     m.Name,
		Phone:    m.Phone,
		Program:  req.Program,
	}
	err = a.db.QueryRowContext(r.Context(), `
INSERT INTO checkins (id, member_id, program)
VALUES ($1, $2, $3)
RETURNING checkin_at
`, c.ID, c.MemberID, c.Program).Scan(&c.CheckinAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "checkin_create_failed")
		return
	}

	go a.syncSheet("checkin", c)
	writeJSON(w, http.StatusCreated, c)
}

func (a *app) handleListBilling(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.QueryContext(r.Context(), `
SELECT
	m.id, m.name, m.phone, m.email, m.program,
	COALESCE(ms.membership_type, ''),
	COALESCE(to_char(ms.start_date, 'YYYY-MM-DD'), ''),
	COALESCE(to_char(ms.end_date, 'YYYY-MM-DD'), ''),
	COALESCE(ms.status, '')
FROM members m
LEFT JOIN memberships ms ON ms.member_id = m.id
ORDER BY
	CASE
		WHEN ms.end_date IS NULL THEN 2
		WHEN ms.end_date < CURRENT_DATE THEN 0
		WHEN ms.end_date <= CURRENT_DATE + INTERVAL '7 days' THEN 1
		ELSE 3
	END,
	ms.end_date ASC NULLS LAST,
	m.created_at DESC
`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "billing_list_failed")
		return
	}
	defer rows.Close()

	records := []billingRecord{}
	for rows.Next() {
		var item billingRecord
		if err := rows.Scan(&item.MemberID, &item.Name, &item.Phone, &item.Email, &item.Program, &item.MembershipType, &item.StartDate, &item.EndDate, &item.Status); err != nil {
			writeError(w, http.StatusInternalServerError, "billing_scan_failed")
			return
		}
		item.Programs = splitPrograms(item.Program)
		item.Status, item.DaysLeft = billingStatus(item.Status, item.EndDate)
		records = append(records, item)
	}
	writeJSON(w, http.StatusOK, records)
}

func (a *app) handleUpsertBilling(w http.ResponseWriter, r *http.Request) {
	memberID := strings.TrimSpace(r.PathValue("id"))
	if memberID == "" {
		writeError(w, http.StatusBadRequest, "invalid_member_id")
		return
	}

	var req struct {
		MembershipType string `json:"membership_type"`
		StartDate      string `json:"start_date"`
		EndDate        string `json:"end_date"`
		Status         string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	req.MembershipType = strings.TrimSpace(req.MembershipType)
	req.StartDate = strings.TrimSpace(req.StartDate)
	req.EndDate = strings.TrimSpace(req.EndDate)
	req.Status = normalizeBillingStatus(req.Status)
	if req.MembershipType == "" {
		req.MembershipType = "Monthly"
	}
	if req.StartDate == "" || req.EndDate == "" || req.Status == "" {
		writeError(w, http.StatusBadRequest, "invalid_billing")
		return
	}
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_start_date")
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_end_date")
		return
	}
	if endDate.Before(startDate) {
		writeError(w, http.StatusBadRequest, "invalid_date_range")
		return
	}

	var exists bool
	if err := a.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM members WHERE id = $1)`, memberID).Scan(&exists); err != nil {
		writeError(w, http.StatusInternalServerError, "member_lookup_failed")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "member_not_found")
		return
	}

	_, err = a.db.ExecContext(r.Context(), `
INSERT INTO memberships (member_id, membership_type, start_date, end_date, status, updated_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (member_id) DO UPDATE SET
	membership_type = EXCLUDED.membership_type,
	start_date = EXCLUDED.start_date,
	end_date = EXCLUDED.end_date,
	status = EXCLUDED.status,
	updated_at = now()
`, memberID, req.MembershipType, req.StartDate, req.EndDate, req.Status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "billing_save_failed")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *app) handleListCheckins(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.QueryContext(r.Context(), `
SELECT c.id, c.member_id, m.name, m.phone, c.program, c.checkin_at
FROM checkins c
JOIN members m ON m.id = c.member_id
ORDER BY c.checkin_at DESC
LIMIT 250
`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "checkin_list_failed")
		return
	}
	defer rows.Close()

	checkins := []checkin{}
	for rows.Next() {
		var c checkin
		if err := rows.Scan(&c.ID, &c.MemberID, &c.Name, &c.Phone, &c.Program, &c.CheckinAt); err != nil {
			writeError(w, http.StatusInternalServerError, "checkin_scan_failed")
			return
		}
		checkins = append(checkins, c)
	}
	writeJSON(w, http.StatusOK, checkins)
}

func billingStatus(savedStatus, endDate string) (string, *int) {
	status := normalizeBillingStatus(savedStatus)
	if status == "" {
		status = "not_set"
	}
	if endDate == "" {
		return status, nil
	}
	end, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return status, nil
	}
	today, _ := time.Parse("2006-01-02", time.Now().Format("2006-01-02"))
	days := int(end.Sub(today).Hours() / 24)
	if days < 0 {
		status = "expired"
	} else if days <= 7 {
		status = "expiring"
	} else if status == "not_set" {
		status = "active"
	}
	return status, &days
}

func normalizeBillingStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "active", "aktif":
		return "active"
	case "paused", "pause", "beku":
		return "paused"
	case "expired", "habis":
		return "expired"
	case "expiring", "mau habis":
		return "expiring"
	default:
		return ""
	}
}

func normalizeProgram(program string) string {
	switch strings.ToLower(strings.TrimSpace(program)) {
	case "bjj":
		return "BJJ"
	case "muay thai", "muaythai":
		return "Muay Thai"
	case "boxing":
		return "Boxing"
	default:
		return ""
	}
}

func normalizePrograms(values []string, fallback string) []string {
	if len(values) == 0 && fallback != "" {
		values = strings.Split(fallback, ",")
	}
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		program := normalizeProgram(value)
		if program == "" || seen[program] {
			continue
		}
		seen[program] = true
		out = append(out, program)
	}
	return out
}

func splitPrograms(value string) []string {
	return normalizePrograms(nil, value)
}

func hasProgram(programs []string, program string) bool {
	for _, item := range programs {
		if item == program {
			return true
		}
	}
	return false
}

func (a *app) findMemberByPhone(ctx context.Context, phone string) (member, string, error) {
	var m member
	var passwordHash string
	err := a.db.QueryRowContext(ctx, `
SELECT id, name, phone, email, camp, program, belt, password_hash, created_at
FROM members
WHERE phone = $1
`, phone).Scan(&m.ID, &m.Name, &m.Phone, &m.Email, &m.Camp, &m.Program, &m.Belt, &passwordHash, &m.CreatedAt)
	m.Programs = splitPrograms(m.Program)
	return m, passwordHash, err
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func (a *app) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" || !a.verifyToken(token) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *app) signToken(subject string, exp time.Time) string {
	payload := fmt.Sprintf("%s|%d", subject, exp.Unix())
	sig := a.hmac(payload)
	return base64.RawURLEncoding.EncodeToString([]byte(payload + "|" + sig))
}

func (a *app) verifyToken(token string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return false
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 {
		return false
	}
	payload := parts[0] + "|" + parts[1]
	if !hmac.Equal([]byte(parts[2]), []byte(a.hmac(payload))) {
		return false
	}
	exp, err := time.ParseDuration(parts[1] + "s")
	_ = exp
	unix, parseErr := parseUnix(parts[1])
	if err != nil || parseErr != nil {
		return false
	}
	return time.Now().Before(time.Unix(unix, 0))
}

func parseUnix(value string) (int64, error) {
	var out int64
	_, err := fmt.Sscanf(value, "%d", &out)
	return out, err
}

func (a *app) hmac(payload string) string {
	mac := hmac.New(sha256.New, a.jwtSecret)
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *app) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if a.corsOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *app) syncSheet(kind string, payload any) {
	if a.sheetsWebhook == "" {
		return
	}
	body, _ := json.Marshal(map[string]any{"type": kind, "payload": payload})
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.sheetsWebhook, bytes.NewReader(body))
	if err != nil {
		log.Printf("sheet sync request failed: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("sheet sync failed: %v", err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		log.Printf("sheet sync returned status %d", resp.StatusCode)
	}
}

func readJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(target)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

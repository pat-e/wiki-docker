// Package backup creates and restores versioned whole-wiki archives.
package backup

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const backupLock int64 = 88421004

var (
	ErrBusy     = errors.New("another backup or restore is running")
	ErrSetup    = errors.New("setup already completed")
	ErrInvalid  = errors.New("invalid wiki backup")
	ErrSettings = errors.New("invalid backup schedule, time, day or retention count")
)

type Service struct {
	db                  *pgxpool.Pool
	dir                 string
	setupLock, treeLock int64
	mu                  sync.Mutex
	running             atomic.Pointer[string]
	uploads             sync.Map // unguessable, single-use token -> *upload
}

func New(db *pgxpool.Pool, dir string, setupLock, treeLock int64) *Service {
	return &Service{db: db, dir: dir, setupLock: setupLock, treeLock: treeLock}
}

func (s *Service) path(name string) string { return filepath.Join(s.dir, name) }

type BackupSettings struct {
	Schedule        string `json:"schedule"`
	Time            string `json:"time"`
	Weekday         int    `json:"weekday"`
	Monthday        int    `json:"monthday"`
	RetainCount     int    `json:"retainCount"`
	SkipIfUnchanged bool   `json:"skipIfUnchanged"`
}

type Status struct {
	LastRunAt       string `json:"lastRunAt"`
	LastStatus      string `json:"lastStatus"`
	LastMessage     string `json:"lastMessage"`
	LastFile        string `json:"lastFile"`
	LastFingerprint string `json:"lastFingerprint"`
	LastPeriod      string `json:"lastPeriod"`
	Running         string `json:"running"`
}

func (b BackupSettings) valid() bool {
	t, err := time.Parse("15:04", b.Time)
	return (b.Schedule == "off" || b.Schedule == "daily" || b.Schedule == "weekly" || b.Schedule == "monthly") &&
		err == nil && t.Format("15:04") == b.Time &&
		b.Weekday >= 0 && b.Weekday <= 6 &&
		b.Monthday >= 1 && b.Monthday <= 28 &&
		b.RetainCount >= 1 && b.RetainCount <= 365
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (s *Service) load(ctx context.Context, q querier) (BackupSettings, Status, error) {
	b := BackupSettings{Schedule: "off", Time: "03:10", Monthday: 1, RetainCount: 7, SkipIfUnchanged: true}
	rows, err := q.Query(ctx, `SELECT key,value FROM app_settings WHERE starts_with(key,'backup_')`)
	if err != nil {
		return b, Status{}, err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return b, Status{}, err
		}
		values[k] = v
		switch k {
		case "backup_schedule":
			b.Schedule = v
		case "backup_time":
			b.Time = v
		case "backup_weekday":
			b.Weekday, _ = strconv.Atoi(v)
		case "backup_monthday":
			b.Monthday, _ = strconv.Atoi(v)
		case "backup_retain_count":
			b.RetainCount, _ = strconv.Atoi(v)
		case "backup_skip_if_unchanged":
			b.SkipIfUnchanged = v == "true"
		}
	}
	st := Status{
		LastRunAt:       values["backup_last_run_at"],
		LastStatus:      values["backup_last_status"],
		LastMessage:     values["backup_last_message"],
		LastFile:        values["backup_last_file"],
		LastFingerprint: values["backup_last_fingerprint"],
		LastPeriod:      values["backup_last_period"],
	}
	if job := s.running.Load(); job != nil {
		st.Running = *job
	}
	if !b.valid() {
		return b, st, ErrSettings
	}
	return b, st, rows.Err()
}

func (s *Service) Settings(ctx context.Context) (BackupSettings, Status, error) {
	return s.load(ctx, s.db)
}

const upsert = `INSERT INTO app_settings(key,value) SELECT key,value FROM jsonb_each_text($1::jsonb)
 ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=now()`

func (s *Service) Save(ctx context.Context, b BackupSettings) error {
	if !b.valid() {
		return ErrSettings
	}
	_, err := s.db.Exec(ctx, upsert, map[string]any{
		"backup_schedule":          b.Schedule,
		"backup_time":              b.Time,
		"backup_weekday":           b.Weekday,
		"backup_monthday":          b.Monthday,
		"backup_retain_count":      b.RetainCount,
		"backup_skip_if_unchanged": b.SkipIfUnchanged,
	})
	return err
}

func (b BackupSettings) due(now time.Time, last string) string {
	if now.Format("15:04") < b.Time {
		return ""
	}
	var period string
	switch b.Schedule {
	case "daily":
		period = now.Format("2006-01-02")
	case "weekly":
		if int(now.Weekday()) == b.Weekday {
			y, w := now.ISOWeek()
			period = fmt.Sprintf("%04d-W%02d", y, w)
		}
	case "monthly":
		if now.Day() == b.Monthday {
			period = now.Format("2006-01")
		}
	}
	if period == last {
		return ""
	}
	return period
}

func (s *Service) StartScheduler(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if err := s.CheckSchedule(ctx, time.Now()); err != nil && !errors.Is(err, ErrBusy) && ctx.Err() == nil {
			log.Printf("scheduled backup: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) CheckSchedule(ctx context.Context, now time.Time) error {
	b, st, err := s.Settings(ctx)
	if err != nil || b.due(now, st.LastPeriod) == "" {
		return err
	}
	_, err = s.run(ctx, now, true)
	return err
}

// Try instead of queuing jobs. A second scheduler must re-read the period
// inside its transaction even if its initial check ran before the first finished.
func (s *Service) begin(ctx context.Context, job string, opts pgx.TxOptions) (pgx.Tx, func(), error) {
	if !s.mu.TryLock() {
		return nil, nil, ErrBusy
	}
	tx, err := s.db.BeginTx(ctx, opts)
	if err != nil {
		s.mu.Unlock()
		return nil, nil, err
	}
	finish := func() { _ = tx.Rollback(context.Background()); s.running.Store(nil); s.mu.Unlock() }
	var locked bool
	if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1)", backupLock).Scan(&locked); err != nil || !locked {
		finish()
		if err == nil {
			err = ErrBusy
		}
		return nil, nil, err
	}
	s.running.Store(&job)
	return tx, finish, nil
}

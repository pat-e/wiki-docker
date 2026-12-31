package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/pat-e/wiki-docker/internal/config"
	"github.com/pat-e/wiki-docker/internal/models"
)

const SessionCookieName = "wiki_session"

type ctxKey struct{}

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func VerifyPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func GenerateToken() (raw string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	hash = HashToken(raw)
	return raw, hash, nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func CreateSession(ctx context.Context, pool *pgxpool.Pool, userID string, days int) (string, time.Time, error) {
	raw, hash, err := GenerateToken()
	if err != nil {
		return "", time.Time{}, err
	}
	exp := time.Now().Add(time.Duration(days) * 24 * time.Hour)
	_, err = pool.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hash, userID, exp,
	)
	if err != nil {
		return "", time.Time{}, err
	}
	return raw, exp, nil
}

func DeleteSession(ctx context.Context, pool *pgxpool.Pool, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	_, err := pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, HashToken(rawToken))
	return err
}

func SetSessionCookie(w http.ResponseWriter, r *http.Request, cfg config.Config, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r, cfg),
	})
}

func ClearSessionCookie(w http.ResponseWriter, r *http.Request, cfg config.Config) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r, cfg),
	})
}

func isSecureRequest(r *http.Request, cfg config.Config) bool {
	switch cfg.SecureCookies {
	case "true", "1", "yes":
		return true
	case "false", "0", "no":
		return false
	default:
		if r.TLS != nil {
			return true
		}
		if cfg.TrustedProxies && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			return true
		}
		return false
	}
}

// UserFromRequest looks up the user of the request's session cookie. It returns nil without an error when there
// is no valid session.
func UserFromRequest(ctx context.Context, pool *pgxpool.Pool, r *http.Request) (*models.User, error) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil, nil
	}
	var u models.User
	err = pool.QueryRow(ctx, `
		SELECT u.id, u.username, u.email, u.display_name, u.role, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW()
	`, HashToken(cookie.Value)).Scan(
		&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Role, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func Middleware(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if u, err := UserFromRequest(r.Context(), pool, r); err == nil && u != nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func UserFromContext(ctx context.Context) *models.User {
	u, _ := ctx.Value(ctxKey{}).(*models.User)
	return u
}

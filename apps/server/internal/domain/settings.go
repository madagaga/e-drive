package domain

import (
	"context"
	"time"
)

// SettingsStore persists the runtime-editable instance settings (table settings of the system database).
// Values are opaque strings: the settings package owns their meaning.
type SettingsStore interface {
	// ListSettings returns every stored setting by key.
	ListSettings(ctx context.Context) (map[string]string, error)
	// SetSetting inserts or replaces a setting.
	SetSetting(ctx context.Context, key, value string) error
	// DeleteSetting removes a setting (a no-op when it is not stored).
	DeleteSetting(ctx context.Context, key string) error
}

// Profile is what the owner can see and edit about the account, besides the credentials.
type Profile struct {
	// DisplayName is the name shown next to the avatar; "" when never set.
	DisplayName string
	CreatedAt   time.Time
	// PasswordChangedAt and TOTPEnrolledAt are nil when unknown (accounts that predate their tracking).
	PasswordChangedAt *time.Time
	TOTPEnrolledAt    *time.Time
}

// ProfileStore reads and edits the profile of the single account.
type ProfileStore interface {
	// Profile returns the profile, or ErrNotFound when no account exists.
	Profile(ctx context.Context) (Profile, error)
	// SetDisplayName replaces the display name.
	SetDisplayName(ctx context.Context, name string) error
}

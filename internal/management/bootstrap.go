package management

import (
	"context"
	"crypto/rand"

	userdomain "github.com/nekoimi/imagor-style/internal/domain/user"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// AdminCredentials exists only for the winning initializer to display once.
// Only the password hash is persisted; an existing user database is untouched.
type AdminCredentials struct {
	Account  string
	Password string
}

func (s *Store) BootstrapAdmin(ctx context.Context) (*AdminCredentials, error) {
	var count int64
	if err := s.DB.WithContext(ctx).Model(&userdomain.User{}).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, nil
	}
	credentials := &AdminCredentials{Account: "admin", Password: rand.Text()}
	hash, err := bcrypt.GenerateFromPassword([]byte(credentials.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	created := false
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize competing processes on the existing catalog row before checking
		// users again. Only the process that commits a new account gets credentials.
		if err := tx.Exec("UPDATE image_catalog SET revision = revision WHERE id = 1").Error; err != nil {
			return err
		}
		if err := tx.Model(&userdomain.User{}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		if err := tx.Create(&userdomain.User{Username: credentials.Account, Email: "admin@imagor.local", Password: string(hash)}).Error; err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !created {
		return nil, nil
	}
	return credentials, nil
}

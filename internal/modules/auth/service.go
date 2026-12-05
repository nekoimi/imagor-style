package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	userdomain "github.com/nekoimi/imagor-style/internal/domain/user"
	"github.com/nekoimi/imagor-style/internal/pkg/errcode"
	"github.com/nekoimi/imagor-style/internal/pkg/idgen"
	"github.com/nekoimi/imagor-style/internal/repository"
)

type Service interface {
	Login(ctx context.Context, req LoginRequest) (*AuthResponse, error)
}

type service struct {
	userRepo  repository.UserRepository
	jwtSecret string
	jwtExpire time.Duration
}

func NewService(userRepo repository.UserRepository, jwtSecret string, jwtExpire time.Duration) Service {
	return &service{userRepo: userRepo, jwtSecret: jwtSecret, jwtExpire: jwtExpire}
}

func (s *service) Login(ctx context.Context, req LoginRequest) (*AuthResponse, error) {
	account := strings.TrimSpace(req.Account)
	if account == "" {
		account = strings.TrimSpace(req.Email)
	}
	var user *userdomain.User
	var err error
	if strings.Contains(account, "@") {
		user, err = s.userRepo.FindByEmail(ctx, strings.ToLower(account))
	} else {
		user, err = s.userRepo.FindByUsername(ctx, account)
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.New(errcode.ErrInvalidCreds)
		}
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return nil, errcode.New(errcode.ErrInvalidCreds)
	}

	token, err := s.generateToken(user.ID)
	if err != nil {
		return nil, err
	}

	return &AuthResponse{
		Token: token,
		User: UserInfo{
			ID:        idgen.FormatID(user.ID),
			Username:  user.Username,
			Email:     user.Email,
			CreatedAt: user.CreatedAt,
		},
	}, nil
}

func (s *service) generateToken(userID int64) (string, error) {
	claims := jwt.MapClaims{
		"sub": idgen.FormatID(userID),
		"exp": time.Now().Add(s.jwtExpire).Unix(),
		"iat": time.Now().Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.jwtSecret))
}

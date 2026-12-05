package user

import "github.com/nekoimi/imagor-style/internal/pkg/timeutil"

type UserResponse struct {
	ID        string             `json:"id"`
	Username  string             `json:"username"`
	Email     string             `json:"email"`
	CreatedAt timeutil.LocalTime `json:"created_at"`
	UpdatedAt timeutil.LocalTime `json:"updated_at"`
}

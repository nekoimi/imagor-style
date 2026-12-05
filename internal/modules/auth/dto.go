package auth

import "github.com/nekoimi/imagor-style/internal/pkg/timeutil"

type LoginRequest struct {
	Account  string `json:"account" binding:"required_without=Email,max=100"`
	Email    string `json:"email" binding:"omitempty,email,max=100"`
	Password string `json:"password" binding:"required"`
}

type AuthResponse struct {
	Token string   `json:"token"`
	User  UserInfo `json:"user"`
}

type UserInfo struct {
	ID        string             `json:"id"`
	Username  string             `json:"username"`
	Email     string             `json:"email"`
	CreatedAt timeutil.LocalTime `json:"created_at"`
}

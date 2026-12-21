package model

type Role struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

const (
	RoleUser  = "ROLE_USER"
	RoleAdmin = "ROLE_ADMIN"
)

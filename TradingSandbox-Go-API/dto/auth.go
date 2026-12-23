package dto

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RegisterRequest struct {
	Password  string `json:"password"`
	Email     string `json:"email"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

type RecoverAccountRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	NewPassword string `json:"newPassword"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type RegenerateCodesRequest struct {
	CurrentPassword string `json:"currentPassword"`
}

// RecoveryCodesDTO carries newly issued codes. They can't be shown again.
type RecoveryCodesDTO struct {
	Codes []string `json:"codes"`
}

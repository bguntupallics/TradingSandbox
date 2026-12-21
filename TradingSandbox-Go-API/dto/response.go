package dto

import "time"

type ErrorResponse struct {
	Timestamp string `json:"timestamp"`
	Status    int    `json:"status"`
	Error     string `json:"error"`
}

type MessageResponse struct {
	Message string `json:"message"`
}

type ValidationErrorResponse struct {
	Timestamp string   `json:"timestamp"`
	Status    int      `json:"status"`
	Error     string   `json:"error"`
	Errors    []string `json:"errors,omitempty"`
}

func NewErrorResponse(status int, message string) ErrorResponse {
	return ErrorResponse{
		Timestamp: time.Now().Format("2006-01-02T15:04:05.999999999"),
		Status:    status,
		Error:     message,
	}
}

// PageResponse matches Spring Data Page<T> JSON shape.
type PageResponse[T any] struct {
	Content       []T  `json:"content"`
	TotalPages    int  `json:"totalPages"`
	TotalElements int  `json:"totalElements"`
	Number        int  `json:"number"` // current page (0-indexed)
	Size          int  `json:"size"`
	First         bool `json:"first"`
	Last          bool `json:"last"`
	Empty         bool `json:"empty"`
}

func NewPageResponse[T any](content []T, page, size, total int) PageResponse[T] {
	if content == nil {
		content = []T{}
	}
	totalPages := 0
	if size > 0 {
		totalPages = (total + size - 1) / size
	}
	return PageResponse[T]{
		Content:       content,
		TotalPages:    totalPages,
		TotalElements: total,
		Number:        page,
		Size:          size,
		First:         page == 0,
		Last:          page >= totalPages-1 || totalPages == 0,
		Empty:         len(content) == 0,
	}
}

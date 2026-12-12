package services

import (
	"errors"
	"log"
	"net/http"
	"social-network-api/internal/pkg"
)

// requestError is an expected failure (not found, conflict...) returned from
// inside a transaction so it is rolled back, and answered with its status.
type requestError struct {
	status  int
	message string
}

func (e *requestError) Error() string {
	return e.message
}

func notFound(message string) error {
	return &requestError{status: http.StatusNotFound, message: message}
}

func badRequest(message string) error {
	return &requestError{status: http.StatusBadRequest, message: message}
}

func conflict(message string) error {
	return &requestError{status: http.StatusConflict, message: message}
}

// errorResponse answers a requestError with its status, and any other error
// (the database failed) with a 500 that hides it from the client and logs it.
func errorResponse[T any](err error) *pkg.ApiResponse[T] {
	var reqErr *requestError
	if errors.As(err, &reqErr) {
		return pkg.NewApiResponse[T](reqErr.status, reqErr.message, nil)
	}

	log.Printf("internal error: %s", err)
	return pkg.NewInternalError[T]()
}

func singleResponse(err error) *pkg.SingleApiResponse {
	if err != nil {
		return errorResponse[interface{}](err)
	}

	return pkg.NewSingleOkSingle()
}

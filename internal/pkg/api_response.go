package pkg

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type ApiResponse[T any] struct {
	Status  int
	Message string
	Data    *T
	// err is the cause of an internal error: logged, never sent
	err error
}

type SingleApiResponse = ApiResponse[interface{}]

func (uc *ApiResponse[T]) Ok() bool {
	return uc.Status == http.StatusOK
}

func (uc *ApiResponse[T]) Response(c *gin.Context) {
	if uc.err != nil {
		_ = c.Error(uc.err)
	}

	if uc.Data == nil {
		c.JSON(uc.Status, gin.H{
			"ok":      uc.Ok(),
			"message": uc.Message,
		})

		return
	}

	c.JSON(uc.Status, gin.H{
		"ok":      uc.Ok(),
		"message": uc.Message,
		"data":    uc.Data})

}

func NewApiResponse[T any](status int, message string, data *T) *ApiResponse[T] {
	return &ApiResponse[T]{Status: status, Message: message, Data: data}
}

func NewBadRequest[T any](message string) *ApiResponse[T] {
	return &ApiResponse[T]{Status: http.StatusBadRequest, Message: message, Data: nil}
}

func NewNotFound[T any](message string) *ApiResponse[T] {
	return &ApiResponse[T]{Status: http.StatusNotFound, Message: message, Data: nil}
}

// NewInternalError answers a generic 500; err goes to the logs of the
// request (see controllers.RequestLogger), not to the client.
func NewInternalError[T any](err error) *ApiResponse[T] {
	return &ApiResponse[T]{Status: http.StatusInternalServerError, Message: "Internal server error", Data: nil, err: err}
}

func NewOk[T any](data *T) *ApiResponse[T] {
	return &ApiResponse[T]{Status: http.StatusOK, Message: "Ok", Data: data}
}

func NewSingleApiResponse(status int, message string) *SingleApiResponse {
	return &SingleApiResponse{Status: status, Message: message, Data: nil}
}

func NewSingleBadRequest(message string) *SingleApiResponse {
	return &SingleApiResponse{Status: http.StatusBadRequest, Message: message, Data: nil}
}

func NewSingleNotFound(message string) *SingleApiResponse {
	return &SingleApiResponse{Status: http.StatusNotFound, Message: message, Data: nil}
}

func NewSingleOkSingle() *SingleApiResponse {
	return &SingleApiResponse{Status: http.StatusOK, Message: "Ok", Data: nil}
}

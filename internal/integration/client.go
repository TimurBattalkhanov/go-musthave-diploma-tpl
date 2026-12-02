package integration

import (
	"fmt"
	"time"

	"github.com/go-resty/resty/v2"
)

type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limit exceeded, retrying after %v", e.RetryAfter)
}

func NewClient() *resty.Client {
	c := resty.New().
		SetTimeout(5 * time.Second).
		SetRetryCount(3).
		SetRetryWaitTime(1 * time.Second).
		SetRetryMaxWaitTime(2 * time.Second).
		AddRetryCondition(retryAfterServerError())
	return c
}

func retryAfterServerError() resty.RetryConditionFunc {
	return func(r *resty.Response, err error) bool {
		return r.StatusCode() >= 500
	}
}

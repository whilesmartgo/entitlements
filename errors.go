package entitlements

import (
	"errors"
	"net/http"

	"github.com/whilesmartgo/apicontract"
	"go.laravel.com/web"
)

// Error is a ledger failure with an HTTP status and a stable problem code.
type Error struct {
	status int
	code   string
	text   string
}

func (e *Error) Error() string { return e.text }

// StatusCode is the HTTP status the error answers with.
func (e *Error) StatusCode() int { return e.status }

// Code is the stable problem code.
func (e *Error) Code() string { return e.code }

var (
	// ErrInsufficient is a consumption the balance can't cover. The
	// operation isn't recorded, so it may be retried after a grant.
	ErrInsufficient = &Error{http.StatusPaymentRequired, "insufficient_allowance", "The allowance does not cover this use."}
	// ErrConflict is an operation already recorded with a different
	// number of units.
	ErrConflict = &Error{http.StatusConflict, "operation_conflict", "This operation was already recorded with a different number of units."}
	// ErrInput is a missing owner, meter or operation, or a number of units
	// that isn't positive.
	ErrInput = &Error{http.StatusUnprocessableEntity, "invalid_ledger_input", "The owner, meter, operation and a positive number of units are required."}
)

// Problem returns err as an RFC 9457 problem response when it is a ledger
// error, and nil otherwise.
func Problem(err error) *web.Response {
	var e *Error
	if !errors.As(err, &e) {
		return nil
	}

	return web.JSON(apicontract.NewProblem(e.status, e.code, e.text)).
		WithStatus(e.status).
		WithHeader("Content-Type", apicontract.ProblemContentType)
}

package auth

import (
	"errors"
	"testing"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		msg  string
		want string
	}{
		{`{"error":"invalid_client","error_description":"AADSTS70002: The client application must be marked as 'mobile.'"}`, apperr.CodeConfigInvalid},
		{`AADSTS700016: Application with identifier 'x' was not found`, apperr.CodeConfigInvalid},
		{`{"error":"invalid_grant","error_description":"AADSTS70008: The refresh token has expired"}`, apperr.CodeAuthRequired},
		{`no token found`, apperr.CodeAuthRequired},
	}
	for _, tt := range tests {
		if got := apperr.From(classify(errors.New(tt.msg), "x")).Code; got != tt.want {
			t.Errorf("%q: code = %q, want %q", tt.msg, got, tt.want)
		}
	}
}

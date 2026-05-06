package authapi

import "errors"

var (
	errPasswordPolicy = errors.New("authapi: password policy")
)

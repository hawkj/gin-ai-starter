package config

// Non-env defaults and fixed tuning constants live in this file (single place).
// Values loaded from environment stay in config.go / RegistrationConfig / etc.

const (
	RegistrationOTPMaxAttempts = 8

	// BcryptTimingDummyPasswordRegister is the password string bcrypt hashes when
	// POST /register is called for an email that already exists (timing alignment).
	BcryptTimingDummyPasswordRegister = "Aa1!Z9#mK2$pL8@vN4&wQ6%xY7&tR5*uI3(oP0)hGfdaB"

	// BcryptTimingDummyPasswordLogin is the password string bcrypt hashes when
	// POST /auth/login is called for an unknown email (timing alignment).
	BcryptTimingDummyPasswordLogin = "unused-login-timing-alignment-dummy-v1!Aa1#"
)

package app

import "testing"

func TestParseTelegramAPICredentials(t *testing.T) {
	const validHash = "0123456789abcdef0123456789abcdef"

	tests := []struct {
		name      string
		apiID     string
		apiHash   string
		wantID    int
		wantHash  string
		wantError bool
	}{
		{name: "both omitted disables MTProto", wantID: 0},
		{name: "valid credentials", apiID: "123456", apiHash: validHash, wantID: 123456, wantHash: validHash},
		{name: "trimmed credentials", apiID: " 123456 ", apiHash: " " + validHash + " ", wantID: 123456, wantHash: validHash},
		{name: "missing API ID", apiHash: validHash, wantError: true},
		{name: "missing API hash", apiID: "123456", wantError: true},
		{name: "non-numeric API ID", apiID: "abc", apiHash: validHash, wantError: true},
		{name: "zero API ID", apiID: "0", apiHash: validHash, wantError: true},
		{name: "API ID over int32", apiID: "2147483648", apiHash: validHash, wantError: true},
		{name: "short API hash", apiID: "123456", apiHash: "abcd", wantError: true},
		{name: "non-hex API hash", apiID: "123456", apiHash: "0123456789abcdef0123456789abcdeg", wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotID, gotHash, err := parseTelegramAPICredentials(tt.apiID, tt.apiHash)
			if tt.wantError {
				if err == nil {
					t.Fatalf("expected an error, got API ID %d and hash %q", gotID, gotHash)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotID != tt.wantID || gotHash != tt.wantHash {
				t.Fatalf("parseTelegramAPICredentials() = (%d, %q), want (%d, %q)", gotID, gotHash, tt.wantID, tt.wantHash)
			}
		})
	}
}

func TestTelegramAPICredentialsFromEnvAcceptsShortNames(t *testing.T) {
	const validHash = "0123456789abcdef0123456789abcdef"
	t.Setenv("TELEGRAM_API_ID", "")
	t.Setenv("TELEGRAM_API_HASH", "")
	t.Setenv("API_ID", "123456")
	t.Setenv("API_HASH", validHash)

	gotID, gotHash, err := telegramAPICredentialsFromEnv()
	if err != nil {
		t.Fatalf("telegramAPICredentialsFromEnv() error = %v", err)
	}
	if gotID != 123456 || gotHash != validHash {
		t.Fatalf("telegramAPICredentialsFromEnv() = (%d, %q), want (%d, %q)", gotID, gotHash, 123456, validHash)
	}
}

func TestTelegramAPICredentialsFromEnvPrefersTelegramNames(t *testing.T) {
	const legacyHash = "0123456789abcdef0123456789abcdef"
	const shortHash = "abcdef0123456789abcdef0123456789"
	t.Setenv("TELEGRAM_API_ID", "654321")
	t.Setenv("TELEGRAM_API_HASH", legacyHash)
	t.Setenv("API_ID", "123456")
	t.Setenv("API_HASH", shortHash)

	gotID, gotHash, err := telegramAPICredentialsFromEnv()
	if err != nil {
		t.Fatalf("telegramAPICredentialsFromEnv() error = %v", err)
	}
	if gotID != 654321 || gotHash != legacyHash {
		t.Fatalf("telegramAPICredentialsFromEnv() = (%d, %q), want (%d, %q)", gotID, gotHash, 654321, legacyHash)
	}
}

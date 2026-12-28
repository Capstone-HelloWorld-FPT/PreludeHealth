package authn

import (
	"testing"
	"time"
)

func TestPasswordArgon2id(t *testing.T) {
	hash, err := HashPassword("s3cr3t-passphrase")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	ok, err := VerifyPassword("s3cr3t-passphrase", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid argon2id, got ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("wrong-password", hash)
	if err != nil || ok {
		t.Fatalf("expected invalid password, got ok=%v err=%v", ok, err)
	}
}

func TestJWTAndOTP(t *testing.T) {
	issuer := &TokenIssuer{
		Secret:     "test-secret-key",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: 30 * 24 * time.Hour,
	}
	tok, _, err := issuer.IssueAccessToken(42, 99, time.Now())
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	claims, err := issuer.ParseAccessToken(tok)
	if err != nil {
		t.Fatalf("ParseAccessToken: %v", err)
	}
	if claims.AccountID != 42 || claims.SessionID != 99 {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	otp, hash, err := GenerateOTP()
	if err != nil || len(otp) != 6 || HashToken(otp) != hash {
		t.Fatalf("unexpected OTP generation: otp=%q hash=%q err=%v", otp, hash, err)
	}
}

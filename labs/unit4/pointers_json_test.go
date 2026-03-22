package unit4

import "testing"

func TestPointerValueVsPointer(t *testing.T) {
	original := Counter{Value: 10}
	IncrementByValue(original)
	if original.Value != 10 {
		t.Fatalf("value receiver changed original, got %d", original.Value)
	}

	IncrementByPointer(&original)
	if original.Value != 11 {
		t.Fatalf("pointer receiver did not change original, got %d", original.Value)
	}
}

func TestJSONRoundTrip_Table(t *testing.T) {
	tests := []struct {
		name   string
		record UserLoginRecord
	}{
		{
			name: "basic",
			record: UserLoginRecord{
				Name:  "Enrtia",
				Email: "enrtia@example.com",
			},
		},
		{
			name: "admin",
			record: UserLoginRecord{
				Name:  "Admin",
				Email: "admin@example.com",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload, err := MarshalRecord(tt.record)
			if err != nil {
				t.Fatalf("MarshalRecord error: %v", err)
			}
			decoded, err := UnmarshalRecord(payload)
			if err != nil {
				t.Fatalf("UnmarshalRecord error: %v", err)
			}
			if decoded.Name != tt.record.Name || decoded.Email != tt.record.Email {
				t.Fatalf("round trip mismatch: got %+v, want %+v", decoded, tt.record)
			}
		})
	}
}

func TestBcryptHashAndVerify(t *testing.T) {
	hash, err := HashPassword("pass1234")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}

	if !VerifyPassword(hash, "pass1234") {
		t.Fatal("expected password to verify")
	}
	if VerifyPassword(hash, "wrong") {
		t.Fatal("expected wrong password to fail")
	}
}

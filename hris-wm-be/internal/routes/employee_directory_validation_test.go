package routes

import "testing"

func TestDirectoryAddressValid(t *testing.T) {
	valid := map[string]any{"ktpProvince": "Aceh", "ktpRegency": "Kabupaten Aceh Selatan", "ktpDistrict": "Bakongan", "ktpVillage": "Keude Bakongan"}
	if !directoryAddressValid(valid, "ktp") {
		t.Fatal("expected valid address hierarchy")
	}
	valid["ktpProvince"] = "invalid province"
	if directoryAddressValid(valid, "ktp") {
		t.Fatal("expected invalid province to be rejected")
	}
	valid["ktpProvince"] = "Aceh"
	valid["ktpDistrict"] = "Kluet Utara"
	if directoryAddressValid(valid, "ktp") {
		t.Fatal("expected mismatched village to be rejected")
	}
}

func TestDirectoryPhoneValid(t *testing.T) {
	for _, value := range []string{"+6281234567890", "081234567890"} {
		if !directoryPhoneValid(value) {
			t.Errorf("expected valid phone %q", value)
		}
	}
	for _, value := range []string{"", "abc", "123"} {
		if directoryPhoneValid(value) {
			t.Errorf("expected invalid phone %q", value)
		}
	}
}

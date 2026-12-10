package routes

import "testing"

func TestTemporaryPasswordIsStrongAndFresh(t *testing.T) {
	first, err := temporaryPassword()
	if err != nil {
		t.Fatal(err)
	}
	second, err := temporaryPassword()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) < 24 || first == second {
		t.Fatal("temporary password is too short or repeated")
	}
}

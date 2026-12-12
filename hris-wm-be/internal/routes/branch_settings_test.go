package routes

import (
	"encoding/json"
	"testing"
)

func TestBranchSettingsJSON(t *testing.T) {
	var body struct{ branchSettings }
	if err := json.Unmarshal([]byte(`{"latitude":-6.2,"longitude":106.8,"radiusM":100,"scheduleType":"fixed","fixedStart":"09:00","fixedEnd":"17:00","fixedDays":[1,2,3],"description":"HQ"}`), &body); err != nil {
		t.Fatal(err)
	}
	if body.Latitude == nil || body.RadiusM == nil || body.ScheduleType == nil || *body.ScheduleType != "fixed" {
		t.Fatalf("settings not bound: %+v", body.branchSettings)
	}
	if message := validateBranchSettings(body.branchSettings, true); message != "" {
		t.Fatal(message)
	}
}

func TestValidateBranchSettingsRejectsInvalidRadiusAndDays(t *testing.T) {
	lat, lon, radius := 0.0, 106.0, 10
	mode, start, end := "fixed", "09:00", "17:00"
	days := []int{1, 1}
	p := branchSettings{Latitude: &lat, Longitude: &lon, RadiusM: &radius, ScheduleType: &mode, FixedStart: &start, FixedEnd: &end, FixedDays: &days}
	if validateBranchSettings(p, true) == "" {
		t.Fatal("radius below minimum accepted")
	}
	radius = 100
	if validateBranchSettings(p, true) == "" {
		t.Fatal("duplicate working day accepted")
	}
}

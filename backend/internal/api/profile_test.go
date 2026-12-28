package api_test

import (
	"testing"
)

func TestTheProfileTakesADateAndClearsTheMiddleName(t *testing.T) {
	a := newApp(t)
	_, token := a.signUp("an@example.test")
	res := a.send("PATCH", "/api/profile", token, M{
		"middle_name": "Van", "date_of_birth": "1990-01-31", "biological_sex": "female",
	}).want(200)
	if res.get("account.date_of_birth") != "1990-01-31" || res.get("account.full_name") != "An Van Nguyen" {
		t.Errorf("got %s", res.Body)
	}
	if name := a.send("PATCH", "/api/profile", token, M{"middle_name": ""}).want(200).get("account.full_name"); name != "An Nguyen" {
		t.Errorf("got %q", name)
	}
	a.send("PATCH", "/api/profile", token, M{"date_of_birth": "2999-01-01"}).want(422)
}

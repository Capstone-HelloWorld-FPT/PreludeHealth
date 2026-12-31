package staffing

import (
	"testing"

	"preludehealth/backend/ent/schema"
)

func TestPracticeHoursMustNotOverlap(t *testing.T) {
	at := func(place string, weekday int, from, to string) schema.PracticeHours {
		return schema.PracticeHours{Place: place, Weekday: weekday, StartsAt: from, EndsAt: to}
	}
	hospital := " Bệnh viện "
	for name, test := range map[string]struct {
		other *string
		hours []schema.PracticeHours
		isOK  bool
	}{
		"one place":                   {nil, []schema.PracticeHours{at("clinic", 1, "07:30", "11:30")}, true},
		"one after the other":         {&hospital, []schema.PracticeHours{at("clinic", 1, "13:00", "17:00"), at("elsewhere", 1, "07:00", "13:00")}, true},
		"same hours on other days":    {&hospital, []schema.PracticeHours{at("clinic", 1, "07:00", "11:00"), at("elsewhere", 2, "07:00", "11:00")}, true},
		"overlap elsewhere":           {&hospital, []schema.PracticeHours{at("clinic", 1, "13:00", "17:00"), at("elsewhere", 1, "07:00", "13:01")}, false},
		"inside the other":            {&hospital, []schema.PracticeHours{at("elsewhere", 1, "09:00", "10:00"), at("clinic", 1, "07:00", "17:00")}, false},
		"twice at the clinic":         {nil, []schema.PracticeHours{at("clinic", 1, "07:00", "11:00"), at("clinic", 1, "07:00", "11:00")}, false},
		"ends before it starts":       {nil, []schema.PracticeHours{at("clinic", 1, "11:00", "07:00")}, false},
		"other place without hours":   {&hospital, []schema.PracticeHours{at("clinic", 1, "07:00", "11:00")}, false},
		"other hours without a place": {nil, []schema.PracticeHours{at("clinic", 1, "07:00", "11:00"), at("elsewhere", 2, "07:00", "11:00")}, false},
		"none at the clinic":          {&hospital, []schema.PracticeHours{at("elsewhere", 1, "07:00", "11:00")}, false},
	} {
		err := PracticeDetails{OtherWorkplace: test.other, Hours: test.hours}.tidied().checkHours()
		if (err == nil) != test.isOK {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

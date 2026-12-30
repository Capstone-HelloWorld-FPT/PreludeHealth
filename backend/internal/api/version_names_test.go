package api_test

import (
	"strings"
	"testing"

	"preludehealth/backend/internal/platform/care"
)

func (t *treated) stored() string { return "/api/episodes/" + t.episode.String() + "/roadmap-versions" }

func TestAVersionIsNamedForStaffOnly(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	a.db.Account.UpdateOneID(p.doctor.id).SetFirstName("Đức").SetLastName("Nguyễn").ExecX(ctx)
	sitting := a.technique("Tập ngồi")
	a.group(care.FitSuitable, sitting)
	a.post(p.doctor, p.path("/examinations"), p.examination(M{"findings": answers(nil), "outpatient_fitness": fitness(nil)})).want(201)

	drafted := a.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(sitting))).want(201)
	first, automatic := drafted.id("roadmap.id"), drafted.get("roadmap.name").(string)
	stamp, suffix, _ := strings.Cut(automatic, "_LoTrinh_")
	a.check(len(stamp) == 14 && suffix == "DucNguyen", "named "+automatic)

	items := "/api/roadmap-versions/" + first.String() + "/items"
	renamed := a.put(p.doctor, items, M{"items": []M{everyDay(sitting)}, "name": "  Tuần đầu  "}).want(200).
		is("roadmap.name", "Tuần đầu").is("roadmap.version_no", 2)
	second := renamed.id("roadmap.id")
	items = "/api/roadmap-versions/" + second.String() + "/items"
	a.put(p.doctor, items, M{"items": []M{everyDay(sitting)}}).want(200).is("roadmap.version_no", 2)
	third := a.put(p.doctor, items, M{"items": []M{everyDay(sitting)}, "name": ""}).want(200).
		is("roadmap.name", automatic).id("roadmap.id")

	p.approve(third).want(200)
	a.put(p.doctor, "/api/roadmap-versions/"+third.String()+"/items", M{"items": []M{everyDay(sitting)}, "name": "Khác"}).
		want(409)
	a.get(p.doctor, p.stored()).want(200).is("versions.0.name", automatic)
	a.get(p.doctor, p.path("/roadmap")).want(200).is("roadmap.name", automatic)
	seen := a.get(p.account, p.path("/roadmap")).want(200)
	a.check(!strings.Contains(seen.Body.String(), "LoTrinh"), "the patient reads the name: "+seen.Body.String())
}

func TestANameLongerThanAHundredCharactersIsRefused(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	body := p.newDraft(everyDay(a.technique("Tập ngồi")))
	body["name"] = strings.Repeat("ộ", 101)
	a.post(p.doctor, p.path("/roadmap-drafts"), body).want(422)
}

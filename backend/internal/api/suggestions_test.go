package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/technique"
	"preludehealth/backend/internal/demo"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
)

const whySuggested = "Phù hợp với giai đoạn co cứng."

func everyOffered(_ context.Context, request care.SuggestionRequest) ([]care.SuggestedExercise, error) {
	var picked []care.SuggestedExercise
	for _, offered := range request.Exercises {
		picked = append(picked, care.SuggestedExercise{
			ProcedureNumber: offered.ProcedureNumber, BodyRegion: offered.BodyRegion,
			PassageNumbers: []int{offered.Passages[0].Number}, Reason: whySuggested,
		})
	}
	return picked, nil
}

func approvedProvider(cfg *config.Config) {
	cfg.AIAPIKey, cfg.AIApprovedProviders = "test", []string{"fake"}
}

func (t *treated) agreesToSuggestions() {
	t.fakes.Purposes = map[uuid.UUID][]care.Purpose{t.patient.ID: {care.AISuggestionsPurpose}}
}

func askingAI(t *testing.T, change ...func(*config.Config)) (*treated, uuid.UUID) {
	t.Helper()
	p := newApp(t, append([]func(*config.Config){approvedProvider}, change...)...).treat()
	p.scoredWhenExamined()
	p.fakes.AIModel, p.fakes.AIAnswer = "fake/model", everyOffered
	p.agreesToSuggestions()
	passage, _ := p.passage()
	sitting := p.technique("Tập ngồi")
	p.db.Technique.UpdateOneID(sitting).SetGuidelineChunkID(passage).ExecX(ctx)
	p.group(care.FitSuitable, sitting)
	return p, sitting
}

func (t *treated) alsoSuits(name string) uuid.UUID {
	t.Helper()
	passage := t.db.GuidelineChunk.Query().OnlyIDX(ctx)
	added := t.technique(name)
	t.db.Technique.UpdateOneID(added).SetGuidelineChunkID(passage).ExecX(ctx)
	t.group(care.FitSuitable, added)
	return added
}

func (t *treated) suggest() response {
	t.Helper()
	return t.post(t.doctor, t.path("/roadmap-suggestions"), M{"client_key": uuid.New()})
}

func (t *treated) draftByHand(technique uuid.UUID) response {
	t.Helper()
	return t.post(t.doctor, t.path("/roadmap-drafts"), t.newDraft(everyDay(technique)))
}

func (t *treated) storedVersions() int {
	return t.db.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(t.episode)).CountX(ctx)
}

func TestNothingThatNamesThePatientIsSentToTheAI(t *testing.T) {
	p, sitting := askingAI(t)
	born := time.Date(1950, 3, 14, 0, 0, 0, 0, time.UTC)
	p.db.Patient.UpdateOneID(p.patient.ID).SetPhone("0912345678").SetContactName("Trần Thị Cúc").
		SetDateOfBirth(born).SetBiologicalSex("female").ExecX(ctx)
	examination := p.examination(M{
		"diagnosis": "Nhồi máu não, nhà ở 12 Lê Lợi", "stage_reason": "Ngã khi làm ở xưởng dệt",
		"outpatient_fitness": fitness(M{"reason": "Con gái đưa đón"}),
	})
	p.post(p.doctor, p.path("/examinations"), examination).want(201)
	p.post(p.doctor, p.path("/treatment-goals"), p.goals(14)).want(201)

	p.suggest().want(201)

	encoded, err := json.Marshal(p.fakes.AIRequests[0])
	p.noError(err)
	sent := string(encoded)
	for _, value := range []string{
		"Trần", "0912345678", "Cúc", "1950", "female", "Lê Lợi", "xưởng dệt", "Con gái", "Tăng huyết áp", "Tự đi chợ",
		"Đi 50 mét", p.patient.ID.String(), p.episode.String(), sitting.String(),
	} {
		p.check(!strings.Contains(sent, value), value+" was sent: "+sent)
	}
	for _, value := range []string{`"spastic"`, `"early_recovery"`, `"ischemic"`, `"left"`, `"Tập ngồi"`} {
		p.check(strings.Contains(sent, value), value+" wasn't sent: "+sent)
	}
}

func TestTheAIIsNotAskedWithoutConsentToIt(t *testing.T) {
	p, sitting := askingAI(t)

	p.fakes.Purposes = nil
	p.suggest().refused("ai_not_agreed")
	p.fakes.Purposes = map[uuid.UUID][]care.Purpose{p.patient.ID: {care.UseAppPurpose, care.ChatPurpose, care.SharingPurpose}}
	p.suggest().refused("ai_not_agreed")
	p.clinic.Consents = patients.Consents{}
	p.suggest().refused("ai_not_agreed")

	p.check(len(p.fakes.AIRequests) == 0 && p.logged("roadmap.ai_requested") == 0, "the AI was asked")
	p.check(p.storedVersions() == 0, "a draft was stored")

	p.group(care.FitCaution, sitting)
	p.suggest().refused("no_suitable_exercise")
}

func TestSuggestionsNeedNoConsentToTheApplication(t *testing.T) {
	p, _ := askingAI(t)
	p.fakes.AppUsers = nil
	p.suggest().want(201).is("roadmap.source", "ai")
}

func TestNoSuggestionLeavesDraftingByHand(t *testing.T) {
	p, sitting := askingAI(t)
	p.fakes.AIAnswer = func(context.Context, care.SuggestionRequest) ([]care.SuggestedExercise, error) {
		return nil, errors.New("the provider is down")
	}
	p.suggest().refused("ai_unavailable")

	var allowed time.Duration
	p.fakes.AIAnswer = func(waiting context.Context, _ care.SuggestionRequest) ([]care.SuggestedExercise, error) {
		if deadline, isSet := waiting.Deadline(); isSet {
			allowed = time.Until(deadline)
		}
		return nil, context.DeadlineExceeded
	}
	p.suggest().refused("ai_unavailable")
	p.check(allowed > 40*time.Second && allowed <= 45*time.Second, "the AI isn't given 45 seconds: "+allowed.String())

	p.fakes.AIModel = ""
	p.suggest().refused("ai_unavailable")
	p.check(len(p.fakes.AIRequests) == 2, "an AI without a model was asked")

	p.fakes.AIModel, p.fakes.AIAnswer = "fake/model", nil
	p.suggest().refused("no_usable_suggestion")
	p.db.Technique.UpdateOneID(sitting).ClearGuidelineChunkID().ExecX(ctx)
	p.suggest().refused("no_usable_suggestion")
	p.check(len(p.fakes.AIRequests) == 3, "an AI was asked about exercises without a passage")

	p.check(p.storedVersions() == 0, "a draft was stored")
	p.draftByHand(sitting).want(201)
	p.suggest().refused("draft_exists")
}

func TestWhatChangesWhileTheAIAnswersStoresNothing(t *testing.T) {
	cases := map[string]struct {
		code   string
		change func(p *treated, sitting uuid.UUID)
	}{
		"a new examination": {"examination_changed", func(p *treated, _ uuid.UUID) { p.examine(false) }},
		"consent withdrawn": {"ai_not_agreed", func(p *treated, _ uuid.UUID) { p.fakes.Purposes = nil }},
		"another group":     {"examination_changed", func(p *treated, sitting uuid.UUID) { p.group(care.FitCaution, sitting) }},
		"a draft by hand":   {"draft_exists", func(p *treated, sitting uuid.UUID) { p.draftByHand(sitting).want(201) }},
		"a guideline no longer in force": {"examination_changed", func(p *treated, _ uuid.UUID) {
			p.db.GuidelineRevision.Update().SetStatus("archived").ExecX(ctx)
		}},
	}
	for name, it := range cases {
		t.Run(name, func(t *testing.T) {
			p, sitting := askingAI(t)
			p.alsoSuits("Tập đứng")
			p.fakes.AIAnswer = func(waiting context.Context, request care.SuggestionRequest) ([]care.SuggestedExercise, error) {
				it.change(p, sitting)
				return everyOffered(waiting, request)
			}

			p.suggest().refused(it.code)

			isFromAI := roadmapversion.SourceEQ(roadmapversion.SourceAi)
			p.check(p.db.RoadmapVersion.Query().Where(isFromAI).CountX(ctx) == 0, "the answer was stored")
		})
	}
}

func TestAnAIDraftHasNoDoseAndKeepsItsExplanation(t *testing.T) {
	p, sitting := askingAI(t)
	draft := p.suggest().want(201).has("roadmap.items", 1).is("roadmap.source", "ai").
		is("roadmap.items.0.origin", "ai").is("roadmap.items.0.ai_reason", whySuggested).
		is("roadmap.items.0.dose", nil).is("roadmap.items.0.frequency", nil).is("roadmap.items.0.is_home", false).
		is("roadmap.items.0.group", "suitable").is("roadmap.items.0.is_doctor_added", false)
	passage := draft.get("roadmap.items.0.citations.0.passage_id")
	p.check(p.hears(p.doctor, "roadmap.drafted") == 1, "the doctor wasn't told of the draft")
	p.approve(draft.id("roadmap.id")).refused("dose_missing")

	dosed := M{"technique_id": sitting, "dose": "10 phút", "is_home": false, "passage_ids": []any{passage}}
	saved := p.put(p.doctor, itemsPath(draft.id("roadmap.id")), M{"items": []M{dosed}}).want(200).
		is("roadmap.source", "ai").is("roadmap.items.0.origin", "ai").is("roadmap.items.0.ai_reason", whySuggested).
		id("roadmap.id")
	p.get(p.doctor, p.path("/roadmap-versions")).want(200).is("versions.0.items.0.ai_reason", whySuggested)
	p.approve(saved).want(200)
}

func TestSendingASuggestionRequestAgainAsksTheAIOnce(t *testing.T) {
	p, sitting := askingAI(t)
	body := M{"client_key": uuid.New()}
	first := p.post(p.doctor, p.path("/roadmap-suggestions"), body).want(201).id("roadmap.id")
	p.post(p.doctor, p.path("/roadmap-suggestions"), body).want(201).is("roadmap.id", first)
	p.check(len(p.fakes.AIRequests) == 1 && p.storedVersions() == 1, "the request was done twice")

	reused := M{"client_key": body["client_key"], "items": []M{everyDay(sitting)}}
	p.post(p.doctor, p.path("/roadmap-drafts"), reused).refused("client_key_reused")
}

func TestTheLogNamesTheModelAndNothingAboutThePatient(t *testing.T) {
	p, _ := askingAI(t)
	p.suggest().want(201)

	entry := p.db.AccessLog.Query().Where(accesslog.ActionEQ("roadmap.ai_requested")).OnlyX(ctx)
	p.check(len(entry.Metadata) == 2, "the log says more than which model")
	p.check(entry.Metadata["provider"] == "fake" && entry.Metadata["model"] == "fake/model", "the model isn't named")

	other := p.treat()
	other.scoredWhenExamined()
	other.agreesToSuggestions()
	other.breakLog()
	other.suggest().want(500)
	other.check(len(other.fakes.AIRequests) == 1, "the AI was asked without a log")
}

func TestNoApprovedProviderMeansNoAIButDraftsByHand(t *testing.T) {
	p, sitting := askingAI(t, func(cfg *config.Config) { cfg.AIApprovedProviders = nil })
	p.suggest().refused("ai_unavailable")
	p.check(len(p.fakes.AIRequests) == 0, "the AI was asked")
	p.draftByHand(sitting).want(201)
}

func TestWhatAnAISuggestedWronglyIsListed(t *testing.T) {
	p, sitting := askingAI(t)
	p.alsoSuits("Tập đứng")
	p.fakes.AIAnswer = func(waiting context.Context, request care.SuggestionRequest) ([]care.SuggestedExercise, error) {
		picked, err := everyOffered(waiting, request)
		for i, offered := range request.Exercises {
			if offered.Name == "Tập đứng" {
				picked[i].PassageNumbers = nil
			}
		}
		return append(picked, care.SuggestedExercise{ProcedureNumber: "999", Reason: "Tự nghĩ ra"}), err
	}

	draft := p.suggest().want(201).has("roadmap.items", 1).has("roadmap.dropped_suggestions", 2).
		is("roadmap.dropped_suggestions.0.name", "Tập đứng").is("roadmap.dropped_suggestions.0.reason", "no_citation").
		is("roadmap.dropped_suggestions.1.name", "Bài ngoài danh sách").
		is("roadmap.dropped_suggestions.1.reason", "not_offered").id("roadmap.id")

	changed := M{"items": []M{{"technique_id": sitting, "dose": "5 phút", "is_home": false}}}
	saved := p.put(p.doctor, itemsPath(draft), changed).want(200).has("roadmap.dropped_suggestions", 2).id("roadmap.id")
	p.get(p.doctor, "/api/roadmap-versions/"+saved.String()).want(200).has("version.dropped_suggestions", 2)
}

func TestOnlyTheMainDoctorAsksForAndReadsWhatAnAISuggested(t *testing.T) {
	p, sitting := askingAI(t)
	_, root := p.signUp(superAdmin)
	head, physio := p.person(headMay...), p.therapist("physical")
	p.assign(physio, "physical")
	for _, token := range []string{root, head.token, physio.token, p.account.token, p.app.doctor().token} {
		p.send("POST", p.path("/roadmap-suggestions"), token, M{"client_key": uuid.New()}).want(403)
	}
	p.check(len(p.fakes.AIRequests) == 0, "somebody else had the AI asked")

	p.fakes.AIAnswer = func(waiting context.Context, request care.SuggestionRequest) ([]care.SuggestedExercise, error) {
		picked, err := everyOffered(waiting, request)
		return append(picked, care.SuggestedExercise{ProcedureNumber: "999"}), err
	}
	draft := p.suggest().want(201).id("roadmap.id")
	dosed := M{"technique_id": sitting, "dose": "10 phút", "is_home": false}
	saved := p.put(p.doctor, itemsPath(draft), M{"items": []M{dosed}}).want(200).id("roadmap.id")
	p.approve(saved).want(200)

	version := "/api/roadmap-versions/" + saved.String()
	for who, url := range map[*person]string{&head: version, &physio: p.path("/roadmap"), &p.account: p.path("/roadmap")} {
		body := p.get(*who, url).want(200).Body.String()
		isHidden := !strings.Contains(body, "ai_reason") && !strings.Contains(body, "dropped_suggestions")
		p.check(isHidden, url+" shows what the AI said: "+body)
	}
}

func TestARemadeDraftStillSaysWhatTheAISuggested(t *testing.T) {
	p, sitting := askingAI(t)
	p.suggest().want(201)
	p.post(p.doctor, p.path("/examinations"), p.examination(nil)).want(201)

	p.get(p.doctor, p.path("/exercise-options")).want(200).
		is("carried_items.0.origin", "ai").is("carried_items.0.ai_reason", whySuggested)
	remade := p.draftByHand(sitting).want(201).is("roadmap.source", "doctor").
		is("roadmap.items.0.origin", "ai").is("roadmap.items.0.ai_reason", whySuggested).id("roadmap.id")
	p.approve(remade).want(200)
	p.draftByHand(sitting).want(201).is("roadmap.items.0.origin", "ai")
}

func TestTheDemoSuggesterDraftsOnADevelopersComputer(t *testing.T) {
	var local config.Config
	p, sitting := askingAI(t, func(cfg *config.Config) {
		cfg.AppEnv, cfg.AIApprovedProviders = "local", []string{"demo"}
		cfg.DemoParts = []string{config.DemoConsents, config.DemoSuggester}
		cfg.DemoAgreedPurposes = []string{string(care.AISuggestionsPurpose)}
		local = *cfg
	})
	standing := p.alsoSuits("Tập đứng")
	p.fakes.DecisionMaker = care.DecisionMaker{Kind: care.PatientDecides, MayConsentToData: true}
	demo.Connect(local, &p.clinic.Ports)
	sameStep := p.db.Technique.Query().Where(technique.IDIn(sitting, standing))
	first := sameStep.Order(ent.Asc(technique.FieldCode)).FirstIDX(ctx)

	p.suggest().want(201).has("roadmap.items", 1).is("roadmap.items.0.technique_id", first).
		is("roadmap.items.0.ai_reason", "Dữ liệu demo: bài đầu tiên của bước này, không phải gợi ý của AI.")
}

func TestADoctorReplacedWhileTheAIAnswersStoresNothing(t *testing.T) {
	p, _ := askingAI(t)
	successor := p.app.doctor()
	p.fakes.AIAnswer = func(waiting context.Context, request care.SuggestionRequest) ([]care.SuggestedExercise, error) {
		p.db.Assignment.Update().Where(assignment.DoctorIDEQ(p.doctor.id)).SetDoctorID(successor.id).ExecX(ctx)
		return everyOffered(waiting, request)
	}

	p.suggest().want(403)

	p.check(p.storedVersions() == 0, "a doctor who no longer treats the patient stored a draft")
}

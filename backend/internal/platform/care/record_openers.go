package care

import "preludehealth/backend/internal/platform/rbac"

// RecordOpeners may open a patient's details: whoever treats them, and staff who see every patient.
var RecordOpeners = []Party{
	{Relation: MainDoctor, Permission: rbac.RoadmapsView},
	{Relation: CoveringDoctor, Permission: rbac.RoadmapsView},
	{Relation: Therapist, Permission: rbac.RoadmapsView},
	{Relation: CoveringTherapist, Permission: rbac.RoadmapsView},
	{Relation: Staff, Permission: rbac.PatientsView},
}

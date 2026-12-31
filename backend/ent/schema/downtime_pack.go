package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// PackOpening is one time somebody opened a backup file, as they reported it afterwards.
type PackOpening struct {
	AccountID int64     `json:"account_id"`
	At        time.Time `json:"at"`
}

// DowntimePack records a backup file made for a day. The file itself is never stored.
type DowntimePack struct {
	ent.Schema
}

func (DowntimePack) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Enum("kind").Values("reception", "clinical"),
		field.Time("day").SchemaType(dateColumn),
		// Whose information is in the file.
		field.JSON("patient_ids", []string{}),
		field.JSON("openings", []PackOpening{}).Default([]PackOpening{}),
		field.Int64("created_by"),
		createdAt(),
	}
}

func (DowntimePack) Edges() []ent.Edge {
	return []ent.Edge{link("creator", Account.Type, "created_by")}
}

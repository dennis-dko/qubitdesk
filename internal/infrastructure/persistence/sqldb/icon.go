package sqldb

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// iconColumn reads and writes an entry's icon as the one column it is kept in:
// a JSON object, and NULL for an entry without one.
type iconColumn struct{ icon *model.Icon }

// keptIcon is the object the column holds.
type keptIcon struct {
	Name    string `json:"name,omitempty"`
	Tone    string `json:"tone,omitempty"`
	Picture string `json:"picture,omitempty"`
}

// Value is what is written into the column.
func (c iconColumn) Value() (driver.Value, error) {
	if *c.icon == (model.Icon{}) {
		return nil, nil
	}

	text, err := json.Marshal(keptIcon(*c.icon))
	if err != nil {
		return nil, fmt.Errorf("writing an icon: %w", err)
	}

	return string(text), nil
}

// Scan reads the column.
func (c iconColumn) Scan(src any) error {
	var (
		text sql.NullString
		kept keptIcon
	)

	if err := text.Scan(src); err != nil {
		return err
	}

	if text.String != "" {
		if err := json.Unmarshal([]byte(text.String), &kept); err != nil {
			return fmt.Errorf("reading an icon: %w", err)
		}
	}

	*c.icon = model.Icon(kept)

	return nil
}

package users

import (
	"fmt"
	"minimal/internal/api"
)

type Record struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}
type Input struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
}

func (v Input) Validate() error {
	if v.Name == nil {
		return fmt.Errorf("name is required")
	}
	if err := api.ValidateString("name", *v.Name); err != nil {
		return err
	}
	if v.Email == nil {
		return fmt.Errorf("email is required")
	}
	if err := api.ValidateString("email", *v.Email); err != nil {
		return err
	}
	return nil
}
func (v Input) Record() Record { return Record{Name: *v.Name, Email: *v.Email} }

// PartialInput reuses Input's wire shape for PATCH semantics: any subset of
// fields may be present. Unknown fields are still rejected by api.Decode.
type PartialInput = Input

// ValidatePartial enforces field-level constraints only for the fields that
// are present in a PATCH body. It is called by the service layer after the
// handler has rejected an empty body.
func (v Input) ValidatePartial() error {
	if v.Name != nil {
		if err := api.ValidateString("name", *v.Name); err != nil {
			return err
		}
	}
	if v.Email != nil {
		if err := api.ValidateString("email", *v.Email); err != nil {
			return err
		}
	}
	return nil
}
func (v Input) IsEmpty() bool {
	if v.Name != nil {
		return false
	}
	if v.Email != nil {
		return false
	}
	return true
}
func (v Input) PatchRecord(current Record) Record {
	out := current
	if v.Name != nil {
		out.Name = *v.Name
	}
	if v.Email != nil {
		out.Email = *v.Email
	}
	return out
}

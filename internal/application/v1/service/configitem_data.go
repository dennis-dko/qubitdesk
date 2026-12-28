package service

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// dataCheck checks what a version of an asset holds against the definition it is
// written under. held is what the version the asset stands at holds, as
// heldValues lists it.
type dataCheck struct {
	*ConfigItemApplicationService

	held map[string]bool
}

// valuePath names where a value stands two ways: as a refusal shows it, with
// the place of an occurrence among several, and by its keys alone - which is
// how a value the item already holds is recognised wherever it has moved to
// among the occurrences of its attribute.
type valuePath struct {
	shown, keys string
}

func (p valuePath) to(key string) valuePath {
	return valuePath{shown: joinPath(p.shown, key), keys: joinPath(p.keys, key)}
}

func (p valuePath) at(i int) valuePath {
	return valuePath{shown: p.shown + "[" + strconv.Itoa(i+1) + "]", keys: p.keys}
}

// heldValues is every value a version holds, each under the keys of where it
// stands. A key is letters and digits only, so neither separator can be part of
// one.
func heldValues(data model.AttributeData) map[string]bool {
	held := map[string]bool{}

	var walk func(data model.AttributeData, parent string)

	walk = func(data model.AttributeData, parent string) {
		for key, occurrences := range data {
			path := joinPath(parent, key)

			for _, occurrence := range occurrences {
				held[path+"="+occurrence.Value] = true
				walk(occurrence.Sub, path)
			}
		}
	}

	walk(data, "")

	return held
}

// attributes checks one level of the values against the attributes of the same
// level of the definition.
func (c dataCheck) attributes(
	ctx context.Context,
	attributes []model.ClassAttribute,
	data model.AttributeData,
	parent valuePath,
) error {
	for key := range data {
		if !slices.ContainsFunc(attributes, func(a model.ClassAttribute) bool { return a.Key == key }) {
			path := parent.to(key).shown

			return apperror.Invalidf("%s is no attribute of the definition", path).
				WithCode("configItemAttributeUnknown", path)
		}
	}

	for _, attribute := range attributes {
		occurrences := data[attribute.Key]
		path := parent.to(attribute.Key)

		if len(occurrences) < attribute.CountMin || len(occurrences) > attribute.CountMax {
			return apperror.Invalidf("%s occurs %d times, where the definition allows %d to %d", path.shown,
				len(occurrences), attribute.CountMin, attribute.CountMax).
				WithCode("configItemCountInvalid", path.shown, attribute.CountMin, attribute.CountMax)
		}

		for i, occurrence := range occurrences {
			at := path
			if attribute.CountMax > 1 {
				at = path.at(i)
			}

			if err := c.value(ctx, attribute, occurrence.Value, at); err != nil {
				return err
			}

			if err := c.attributes(ctx, attribute.Sub, occurrence.Sub, at); err != nil {
				return err
			}
		}
	}

	return nil
}

// value checks one value against the type of its attribute.
func (c dataCheck) value(ctx context.Context, attribute model.ClassAttribute, value string, path valuePath) error {
	if attribute.Type == model.AttributeSection {
		if value != "" {
			return refuseValue(path, attribute.Type)
		}

		return nil
	}

	if attribute.Required && strings.TrimSpace(value) == "" {
		return apperror.Invalidf("%s may not be empty", path.shown).WithCode("configItemValueRequired", path.shown)
	}

	if value == "" {
		return nil
	}

	limit := model.MaxAttributeValueLength
	if attribute.Type == model.AttributeText && attribute.MaxLength > 0 {
		limit = attribute.MaxLength
	}

	if model.TooLong(value, limit) {
		return apperror.Invalidf("%s is longer than %d characters", path.shown, limit).
			WithCode("configItemValueTooLong", path.shown, limit)
	}

	switch attribute.Type {
	case model.AttributeDate:
		if _, err := time.Parse(time.DateOnly, value); err != nil {
			return refuseValue(path, attribute.Type)
		}
	case model.AttributeDateTime:
		if _, err := time.Parse(time.RFC3339, value); err != nil {
			return refuseValue(path, attribute.Type)
		}
	case model.AttributeGeneralCatalog, model.AttributeCIClassReference, model.AttributeContact,
		model.AttributeOrganisation:
		// Written the one way an id is written, so that the same record is the
		// same value to the comparisons that decide "unchanged" and "kept".
		id, err := strconv.ParseUint(value, 10, 32)
		if err != nil || id == 0 || strconv.FormatUint(id, 10) != value {
			return refuseValue(path, attribute.Type)
		}

		return c.reference(ctx, attribute, uint(id), path, c.held[path.keys+"="+value])
	}

	return nil
}

// reference checks that an id names what its attribute points at, and that what
// it names is still offered unless it is kept: the version the item stands at
// holds the same value in the same place.
func (c dataCheck) reference(
	ctx context.Context,
	attribute model.ClassAttribute,
	id uint,
	path valuePath,
	kept bool,
) error {
	switch attribute.Type {
	case model.AttributeGeneralCatalog:
		entry, err := c.entry(ctx, id, attribute.Catalog)
		if err != nil {
			return err
		}

		if entry == nil {
			return refuseValue(path, attribute.Type)
		}

		return stillOffered(entry, kept)
	case model.AttributeCIClassReference:
		item, err := c.items.GetByID(ctx, id)
		if apperror.KindOf(err) == apperror.KindNotFound {
			return refuseValue(path, attribute.Type)
		}

		if err != nil {
			return err
		}

		class, err := c.catalog.GetByID(ctx, item.ClassID)
		if err != nil {
			return err
		}

		if !slices.Contains(attribute.Classes, class.Name) {
			return refuseValue(path, attribute.Type)
		}
	case model.AttributeContact:
		contact, err := c.contacts.GetByID(ctx, id)
		if apperror.KindOf(err) == apperror.KindNotFound {
			return refuseValue(path, attribute.Type)
		}

		if err != nil {
			return err
		}

		if !contact.Valid && !kept {
			return apperror.Conflictf("the contact %q is no longer offered", contact.Name).
				WithCode("contactRetired", contact.Name)
		}
	case model.AttributeOrganisation:
		organisation, err := c.organisations.GetByID(ctx, id)
		if apperror.KindOf(err) == apperror.KindNotFound {
			return refuseValue(path, attribute.Type)
		}

		if err != nil {
			return err
		}

		if !organisation.Valid && !kept {
			return apperror.Conflictf("the organisation %q is no longer offered", organisation.Name).
				WithCode("organisationRetired", organisation.Name)
		}
	}

	return nil
}

// refuseValue refuses a value that is not of its attribute's type.
func refuseValue(path valuePath, kind model.AttributeType) error {
	return apperror.Invalidf("%s holds no value a %s can have", path.shown, kind).
		WithCode("configItemValueInvalid", path.shown, string(kind))
}

// joinPath names an attribute by the keys above it.
func joinPath(parent, key string) string {
	if parent == "" {
		return key
	}

	return parent + "::" + key
}

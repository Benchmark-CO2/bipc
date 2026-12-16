package main

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/Benchmark-CO2/bipc/internal/data"
	"github.com/Benchmark-CO2/bipc/internal/validator"
	"github.com/google/uuid"
)

// remapFloorID translates a floor id from the original unit to the equivalent
// floor id of the new unit using the index mappings used when duplicating
// units. It reports whether the floor could be mapped.
func remapFloorID(floorID uuid.UUID, oldIndexToID, newIndexToID map[int]uuid.UUID) (uuid.UUID, bool) {
	for idx, oldID := range oldIndexToID {
		if oldID == floorID {
			newID, exists := newIndexToID[idx]
			return newID, exists
		}
	}
	return uuid.Nil, false
}

// duplicateOption creates a copy of an option with all its modules and optional customizations.
// Parameters:
//   - originalOption: the source option to duplicate
//   - newOptionID: UUID for the new option
//   - customUnitID: UUID of the unit that will own this option
//   - customName: "" = generate incremented name, string = use this name
//   - customActive: nil = preserve original active state, *bool = use this value
//   - customRoleID: nil = preserve original role, *uuid.UUID = use this role ID
//   - oldFloorIndexToID: floor index to ID mapping from original unit (nil if no floor mapping needed)
//   - newFloorIndexToID: floor index to ID mapping for new unit (nil if no floor mapping needed)
func (app *application) duplicateOption(
	originalOption *data.Option,
	newOptionID, customUnitID uuid.UUID,
	customName string,
	customActive *bool,
	customRoleID *uuid.UUID,
	oldFloorIndexToID, newFloorIndexToID map[int]uuid.UUID,
) (*data.Option, error) {
	name := customName
	if name == "" {
		name = generateDuplicateName(originalOption.Name)
	}

	active := originalOption.Active
	if customActive != nil {
		active = *customActive
	}

	roleID := originalOption.RoleID
	if customRoleID != nil {
		roleID = *customRoleID
	}

	duplicatedOption := &data.Option{
		ID:     newOptionID,
		UnitID: customUnitID,
		RoleID: roleID,
		Name:   name,
		Active: active,
	}

	err := app.models.Options.Insert(duplicatedOption)
	if err != nil {
		return nil, err
	}

	for _, moduleInfo := range originalOption.Modules {
		originalModule, err := app.models.Modules.Get(moduleInfo.ID)
		if err != nil {
			return nil, err
		}

		newModuleID, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}

		var newFloorIDs []uuid.UUID
		var newUnitIDPtr *uuid.UUID

		// If floor mapping is provided (unit duplication), map floor IDs by index
		if oldFloorIndexToID != nil && newFloorIndexToID != nil {
			for _, oldFloorID := range originalModule.FloorIDs {
				// Find the index of the old floor
				for idx, fID := range oldFloorIndexToID {
					if fID == oldFloorID {
						if newFID, exists := newFloorIndexToID[idx]; exists {
							newFloorIDs = append(newFloorIDs, newFID)
						}
						break
					}
				}
			}

			if originalModule.UnitID != nil {
				newUnitIDPtr = &customUnitID
			}
		}

		_, err = app.duplicateModule(originalModule, newModuleID, newOptionID, newFloorIDs, newUnitIDPtr)
		if err != nil {
			return nil, err
		}
	}

	for _, occurrence := range originalOption.UnknownModules {
		newOccurrenceID, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}

		// Remap the occurrence floors to the new unit when duplicating across
		// units, mirroring how conventional modules remap their floor IDs by
		// index. Without a mapping the floors are preserved.
		floorIDs := occurrence.FloorIDs
		if oldFloorIndexToID != nil && newFloorIndexToID != nil {
			remapped := make([]uuid.UUID, 0, len(occurrence.FloorIDs))
			for _, oldFloorID := range occurrence.FloorIDs {
				if newFloorID, ok := remapFloorID(oldFloorID, oldFloorIndexToID, newFloorIndexToID); ok {
					remapped = append(remapped, newFloorID)
				}
			}
			floorIDs = remapped
		}

		newOccurrence := &data.UnknownModuleOccurrence{
			ID:              newOccurrenceID,
			OptionID:        newOptionID,
			UnknownModuleID: occurrence.UnknownModuleID,
			UserID:          occurrence.UserID,
			FloorIDs:        floorIDs,
			Materials:       occurrence.Materials,
		}

		if _, err := app.models.UnknownModules.InsertOccurrence(newOccurrence); err != nil {
			return nil, err
		}
	}

	return app.models.Options.GetByID(newOptionID)
}

func (app *application) createOptionHandler(w http.ResponseWriter, r *http.Request) {
	unitID, err := app.readUUIDParam(r, "unitID")
	if err != nil {
		app.notFoundResponse(w, r)
		return
	}

	roleID, err := app.readUUIDParam(r, "roleID")
	if err != nil {
		app.notFoundResponse(w, r)
		return
	}

	var input struct {
		Name   string `json:"name"`
		Active bool   `json:"active"`
	}

	err = app.readJSON(w, r, &input)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	option := &data.Option{
		UnitID: unitID,
		RoleID: roleID,
		Name:   input.Name,
		Active: input.Active,
	}

	v := validator.New()

	if data.ValidateOption(v, option); !v.Valid() {
		app.failedValidationResponse(w, r, v.Errors)
		return
	}

	optionID, err := uuid.NewV7()
	if err != nil {
		app.serverErrorResponse(w, r, err)
		return
	}
	option.ID = optionID

	err = app.models.Options.Insert(option)
	if err != nil {
		switch {
		case errors.Is(err, data.ErrInvalidUnitID),
			errors.Is(err, data.ErrUnitIsNotTower),
			errors.Is(err, data.ErrInvalidRoleID),
			errors.Is(err, data.ErrOptionHasOutdatedModules):
			app.unprocessableEntityResponse(w, r, err)
		default:
			app.serverErrorResponse(w, r, err)
		}
		return
	}

	headers := make(http.Header)
	headers.Set("Location", fmt.Sprintf("/v1/tower-options/%s", option.ID))

	err = app.writeJSON(w, http.StatusCreated, envelope{"option": option}, headers)
	if err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

func (app *application) readOptionHandler(w http.ResponseWriter, r *http.Request) {
	id, err := app.readUUIDParam(r, "optionID")
	if err != nil {
		app.notFoundResponse(w, r)
		return
	}

	option, err := app.models.Options.GetByID(id)
	if err != nil {
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
			app.resourceNotFoundResponse(w, r, "option")
		default:
			app.serverErrorResponse(w, r, err)
		}
		return
	}

	err = app.writeJSON(w, http.StatusOK, envelope{"option": option}, nil)
	if err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

func (app *application) listOptionsHandler(w http.ResponseWriter, r *http.Request) {
	unitID, err := app.readUUIDParam(r, "unitID")
	if err != nil {
		app.notFoundResponse(w, r)
		return
	}

	roleID, err := app.readUUIDParam(r, "roleID")
	if err != nil {
		app.notFoundResponse(w, r)
		return
	}

	options, err := app.models.Options.GetAllByRole(unitID, roleID)
	if err != nil {
		app.serverErrorResponse(w, r, err)
		return
	}

	err = app.writeJSON(w, http.StatusOK, envelope{"options": options}, nil)
	if err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

func (app *application) updateOptionHandler(w http.ResponseWriter, r *http.Request) {
	id, err := app.readUUIDParam(r, "optionID")
	if err != nil {
		app.notFoundResponse(w, r)
		return
	}

	option, err := app.models.Options.GetByID(id)
	if err != nil {
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
			app.resourceNotFoundResponse(w, r, "option")
		default:
			app.serverErrorResponse(w, r, err)
		}
		return
	}

	var input struct {
		Name   *string `json:"name"`
		Active *bool   `json:"active"`
	}

	err = app.readJSON(w, r, &input)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if input.Name != nil {
		option.Name = *input.Name
	}

	if input.Active != nil {
		option.Active = *input.Active
	}

	v := validator.New()

	if data.ValidateOption(v, option); !v.Valid() {
		app.failedValidationResponse(w, r, v.Errors)
		return
	}

	err = app.models.Options.Update(option)
	if err != nil {
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
			app.resourceNotFoundResponse(w, r, "option")
		case errors.Is(err, data.ErrOptionHasOutdatedModules):
			app.unprocessableEntityResponse(w, r, err)
		default:
			app.serverErrorResponse(w, r, err)
		}
		return
	}

	err = app.writeJSON(w, http.StatusOK, envelope{"option": option}, nil)
	if err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

func (app *application) deleteOptionHandler(w http.ResponseWriter, r *http.Request) {
	id, err := app.readUUIDParam(r, "optionID")
	if err != nil {
		app.notFoundResponse(w, r)
		return
	}

	err = app.models.Options.Delete(id)
	if err != nil {
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
			app.resourceNotFoundResponse(w, r, "option")
		default:
			app.serverErrorResponse(w, r, err)
		}
		return
	}

	err = app.writeJSON(w, http.StatusOK, envelope{"message": "tower option successfully deleted"}, nil)
	if err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

func (app *application) duplicateOptionHandler(w http.ResponseWriter, r *http.Request) {
	optionID, err := app.readUUIDParam(r, "optionID")
	if err != nil {
		app.notFoundResponse(w, r)
		return
	}

	originalOption, err := app.models.Options.GetByID(optionID)
	if err != nil {
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
			app.resourceNotFoundResponse(w, r, "option")
		default:
			app.serverErrorResponse(w, r, err)
		}
		return
	}

	newOptionID, err := uuid.NewV7()
	if err != nil {
		app.serverErrorResponse(w, r, err)
		return
	}

	active := true
	duplicatedOption, err := app.duplicateOption(
		originalOption,
		newOptionID,
		originalOption.UnitID,
		"",       // generates name
		&active,  // force active=true
		nil,      // keep original role
		nil, nil, // no floor mapping
	)
	if err != nil {
		switch {
		case errors.Is(err, data.ErrInvalidUnitID),
			errors.Is(err, data.ErrUnitIsNotTower),
			errors.Is(err, data.ErrInvalidRoleID):
			app.unprocessableEntityResponse(w, r, err)
		case errors.Is(err, data.ErrZeroArea):
			app.badRequestResponse(w, r, err)
		default:
			app.serverErrorResponse(w, r, err)
		}
		return
	}

	headers := make(http.Header)
	headers.Set("Location", fmt.Sprintf("/v1/tower-options/%s", duplicatedOption.ID))

	err = app.writeJSON(w, http.StatusCreated, envelope{"option": duplicatedOption}, headers)
	if err != nil {
		app.serverErrorResponse(w, r, err)
	}
}

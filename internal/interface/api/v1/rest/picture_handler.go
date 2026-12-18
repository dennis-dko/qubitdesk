package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// PictureHandler serves the picture somebody is shown by: theirs to read, to
// change and to take away, and there is no route to anybody else's.
type PictureHandler struct {
	pictures *service.PictureService
	authz    *Authorizer
}

// NewPictureHandler creates the handler.
func NewPictureHandler(pictures *service.PictureService, authz *Authorizer) *PictureHandler {
	return &PictureHandler{pictures: pictures, authz: authz}
}

// PictureRequest is a picture to keep: the image as a PNG or JPEG data URI, and
// the part of it to show, as fractions of the whole. No crop is the whole image;
// no image is another part of the picture already kept.
type PictureRequest struct {
	Image string        `json:"image"`
	Crop  *CropResponse `json:"crop"`
}

// PictureResponse is the picture kept, as the copy the interface draws, and the
// version /me reports for it.
type PictureResponse struct {
	Image   string `json:"image"`
	Version int64  `json:"version"`
}

// PictureSourceResponse is what another part of the picture is chosen from, and
// the part shown now - none for the whole.
type PictureSourceResponse struct {
	Image string        `json:"image"`
	Crop  *CropResponse `json:"crop"`
}

// owner is the account a request is about, refused on an installation without
// sign-in, where there is no account to show a picture for.
func (h *PictureHandler) owner(c *gofr.Context) (*model.User, error) {
	principal, err := h.authz.Principal(c)
	if err != nil {
		return nil, err
	}

	if !h.authz.Enabled() || principal.User == nil {
		return nil, toHTTPError(apperror.Conflictf(
			"this instance runs without authentication, so there is no account to show a picture for").
			WithCode("noAuthNoPicture"))
	}

	return principal.User, nil
}

// Get handles GET /api/v1/me/picture.
func (h *PictureHandler) Get(c *gofr.Context) (any, error) {
	user, err := h.owner(c)
	if err != nil {
		return nil, err
	}

	picture, err := h.pictures.Picture(c, user.ID)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return PictureResponse{Image: picture.Image, Version: picture.UpdatedAt.UnixMilli()}, nil
}

// Save handles PUT /api/v1/me/picture.
func (h *PictureHandler) Save(c *gofr.Context) (any, error) {
	user, err := h.owner(c)
	if err != nil {
		return nil, err
	}

	var req PictureRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	var crop model.Crop
	if req.Crop != nil {
		crop = cropFrom(*req.Crop)
	}

	var picture *model.Picture

	if req.Image == "" {
		picture, err = h.pictures.Recrop(c, user.ID, crop)
	} else {
		picture, err = h.pictures.Keep(c, user.ID, req.Image, crop)
	}

	if err != nil {
		return nil, toHTTPError(err)
	}

	return PictureResponse{Image: picture.Image, Version: picture.UpdatedAt.UnixMilli()}, nil
}

// Source handles GET /api/v1/me/picture/source: what another part of the picture
// is chosen from, and the part shown now. A route of its own rather than more of
// GET /me/picture, which every device asks whenever the picture changes, because
// this is many times the size and only the chooser wants it.
func (h *PictureHandler) Source(c *gofr.Context) (any, error) {
	user, err := h.owner(c)
	if err != nil {
		return nil, err
	}

	picture, err := h.pictures.Source(c, user.ID)
	if err != nil {
		return nil, toHTTPError(err)
	}

	answer := PictureSourceResponse{Image: picture.Source}

	if !picture.Crop.Whole() {
		answer.Crop = &CropResponse{X: picture.Crop.X, Y: picture.Crop.Y, W: picture.Crop.W, H: picture.Crop.H}
	}

	return answer, nil
}

// Delete handles DELETE /api/v1/me/picture.
func (h *PictureHandler) Delete(c *gofr.Context) (any, error) {
	user, err := h.owner(c)
	if err != nil {
		return nil, err
	}

	if err := h.pictures.Remove(c, user.ID); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]any{"removed": true}, nil
}

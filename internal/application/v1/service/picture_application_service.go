package service

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/imaging"
)

// maxPictureBytes bounds what may arrive as a picture, as a data URI. The page
// sends a copy it scaled to at most 1,024 pixels across first, a few hundred
// kilobytes of a photograph that left the telephone at several megabytes; the
// bound is for anything else that sends one.
const maxPictureBytes = 1 << 20

// PictureService keeps the picture each account is shown by, asked for by the
// maintainer on 2026-12-02 in place of the account's name on the bar.
type PictureService struct {
	pictures repository.PictureRepository
	now      func() time.Time
}

// NewPictureService creates the service.
func NewPictureService(pictures repository.PictureRepository) *PictureService {
	return &PictureService{pictures: pictures, now: time.Now}
}

// Picture returns somebody's picture, or a not-found error when they have none.
func (s *PictureService) Picture(ctx context.Context, userID uint) (*model.Picture, error) {
	return s.pictures.ForUser(ctx, userID)
}

// Version is when somebody's picture last changed, in milliseconds since the
// epoch, and zero when they have none: the interface asks for the picture again
// when this moves, and only then.
func (s *PictureService) Version(ctx context.Context, userID uint) (int64, error) {
	at, found, err := s.pictures.ChangedAt(ctx, userID)
	if err != nil || !found {
		return 0, err
	}

	return at.UnixMilli(), nil
}

// Keep makes the copy of a picture the interface draws, from the part its owner
// chose, and keeps it in place of the one before - with the picture itself,
// written out again, which is what another part is chosen from later.
func (s *PictureService) Keep(ctx context.Context, userID uint, dataURI string, crop model.Crop) (*model.Picture, error) {
	source, err := recodedPicture(dataURI, model.PictureSourceSize)
	if err != nil {
		return nil, err
	}

	return s.cut(ctx, userID, source, crop)
}

// recodedPicture writes a picture somebody sent out again, no larger than side
// either way. Held to what a logo is held to - a PNG or a JPEG, no larger than
// the bound, and no more pixels than imaging will scale - because it is decoded
// here, from bytes somebody chose.
func recodedPicture(dataURI string, side int) (string, error) {
	if !isRasterImage(dataURI) {
		return "", apperror.Invalidf("a picture must be a PNG or a JPEG").WithCode("pictureNotRaster")
	}

	if len(dataURI) > maxPictureBytes {
		return "", apperror.Invalidf("a picture must be smaller than %d KB", maxPictureBytes/1024).
			WithCode("pictureTooLarge", maxPictureBytes/1024)
	}

	pixels, err := imaging.PixelsIn(dataURI)
	if err != nil {
		return "", apperror.Invalidf("a picture must be a PNG or a JPEG").WithCode("pictureNotRaster")
	}

	if pixels > imaging.MaxPixels {
		return "", apperror.Invalidf("a picture must be at most %d megapixels", imaging.MaxPixels>>20).
			WithCode("pictureTooManyPixels", imaging.MaxPixels>>20)
	}

	recoded, err := imaging.Recode(dataURI, side)
	if err != nil {
		return "", apperror.Invalidf("a picture must be a PNG or a JPEG").WithCode("pictureNotRaster")
	}

	return recoded, nil
}

// Recrop shows another part of the picture somebody has, cut from what the part
// before was cut from - sent the part alone, so the picture is neither sent
// again nor written out again for every choice. Not found when they have none.
func (s *PictureService) Recrop(ctx context.Context, userID uint, crop model.Crop) (*model.Picture, error) {
	kept, err := s.Source(ctx, userID)
	if err != nil {
		return nil, err
	}

	return s.cut(ctx, userID, kept.Source, crop)
}

// Source returns somebody's picture with what another part of it is chosen
// from, and the part shown now. A picture kept before sources were has only its
// copy, so the copy is what is chosen from, whole.
func (s *PictureService) Source(ctx context.Context, userID uint) (*model.Picture, error) {
	kept, err := s.pictures.SourceOf(ctx, userID)
	if err != nil {
		return nil, err
	}

	if kept.Source == "" {
		kept.Source, kept.Crop = kept.Image, model.Crop{}
	}

	return kept, nil
}

// cut makes the copy of the chosen part of source and keeps the two together.
func (s *PictureService) cut(ctx context.Context, userID uint, source string, crop model.Crop) (*model.Picture, error) {
	copied, err := imaging.Fit(source, asCrop(crop), model.PictureSize, model.PictureSize)
	if err != nil {
		return nil, apperror.Invalidf("a picture must be a PNG or a JPEG").WithCode("pictureNotRaster")
	}

	// In whole seconds, because MySQL keeps a DATETIME to the second and rounds
	// what is finer: the version a save answered with and the one /me read back
	// came out a second apart there.
	picture := &model.Picture{
		UserID: userID, Image: copied, Source: source, Crop: crop,
		UpdatedAt: s.now().UTC().Truncate(time.Second),
	}

	if err := s.pictures.Replace(ctx, picture); err != nil {
		return nil, err
	}

	return picture, nil
}

// Remove takes somebody's picture away. Having none is not an error: the bar
// draws the initials either way.
func (s *PictureService) Remove(ctx context.Context, userID uint) error {
	_, err := s.pictures.Delete(ctx, userID)

	return err
}

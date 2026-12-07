package postgresql

import (
	"context"

	"github.com/free5gc/udr/internal/db"
)

func (u *udrPostgres) GetInfluenceData(ctx context.Context, influenceId string) (db.Document, error) {
	return u.getOne(ctx, tableInfluenceData, "influence_id = $1", influenceId)
}

func (u *udrPostgres) PutInfluenceData(ctx context.Context, influenceId string, data db.Document) (bool, error) {
	return u.putOne(ctx, tableInfluenceData, "influence_id = $1", data, influenceId)
}

func (u *udrPostgres) DeleteInfluenceData(ctx context.Context, influenceId string) error {
	return u.deleteOne(ctx, tableInfluenceData, "influence_id = $1", influenceId)
}

func (u *udrPostgres) GetPfd(ctx context.Context, applicationId string) (db.Document, error) {
	return u.getOne(ctx, tablePfd, "application_id = $1", applicationId)
}

func (u *udrPostgres) PutPfd(ctx context.Context, applicationId string, data db.Document) (bool, error) {
	return u.putOne(ctx, tablePfd, "application_id = $1", data, applicationId)
}

func (u *udrPostgres) DeletePfd(ctx context.Context, applicationId string) error {
	return u.deleteOne(ctx, tablePfd, "application_id = $1", applicationId)
}

func (u *udrPostgres) ListPfds(ctx context.Context) ([]db.Document, error) {
	return u.list(ctx, tablePfd, "true")
}

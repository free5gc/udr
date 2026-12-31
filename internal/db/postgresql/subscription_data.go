package postgresql

import (
	"context"
	"fmt"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
)

func (u *udrPostgres) GetAmf3gppRegistration(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableAmf3gppRegistration, "ue_id = $1", ueId)
}

func (u *udrPostgres) PutAmf3gppRegistration(ctx context.Context, ueId string, data db.Document) error {
	_, err := u.putOne(ctx, tableAmf3gppRegistration, "ue_id = $1", data, ueId)
	return err
}

func (u *udrPostgres) PatchAmf3gppRegistration(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return u.patchOne(ctx, tableAmf3gppRegistration, "ue_id = $1", patch, ueId)
}

func (u *udrPostgres) GetAmfNon3gppRegistration(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableAmfNon3gppRegistration, "ue_id = $1", ueId)
}

func (u *udrPostgres) PutAmfNon3gppRegistration(ctx context.Context, ueId string, data db.Document) error {
	_, err := u.putOne(ctx, tableAmfNon3gppRegistration, "ue_id = $1", data, ueId)
	return err
}

func (u *udrPostgres) PatchAmfNon3gppRegistration(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return u.patchOne(ctx, tableAmfNon3gppRegistration, "ue_id = $1", patch, ueId)
}

func (u *udrPostgres) GetSmfRegistration(ctx context.Context, ueId string, pduSessionId int32) (db.Document, error) {
	return u.getOne(ctx, tableSmfRegistration, "ue_id = $1 AND pdu_session_id = $2::jsonb", ueId, fmt.Sprint(pduSessionId))
}

func (u *udrPostgres) PutSmfRegistration(
	ctx context.Context, ueId string, pduSessionId int32, data db.Document,
) (bool, error) {
	return u.putOne(ctx, tableSmfRegistration, "ue_id = $1 AND pdu_session_id = $2::jsonb",
		data, ueId, fmt.Sprint(pduSessionId))
}

func (u *udrPostgres) DeleteSmfRegistration(ctx context.Context, ueId string, pduSessionId int32) error {
	return u.deleteOne(ctx, tableSmfRegistration, "ue_id = $1 AND pdu_session_id = $2::jsonb",
		ueId, fmt.Sprint(pduSessionId))
}

func (u *udrPostgres) GetSmsf3gppRegistration(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableSmsf3gppRegistration, "ue_id = $1", ueId)
}

func (u *udrPostgres) PutSmsf3gppRegistration(ctx context.Context, ueId string, data db.Document) error {
	_, err := u.putOne(ctx, tableSmsf3gppRegistration, "ue_id = $1", data, ueId)
	return err
}

func (u *udrPostgres) DeleteSmsf3gppRegistration(ctx context.Context, ueId string) error {
	return u.deleteOne(ctx, tableSmsf3gppRegistration, "ue_id = $1", ueId)
}

func (u *udrPostgres) GetSmsfNon3gppRegistration(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableSmsfNon3gppRegistration, "ue_id = $1", ueId)
}

func (u *udrPostgres) PutSmsfNon3gppRegistration(ctx context.Context, ueId string, data db.Document) error {
	_, err := u.putOne(ctx, tableSmsfNon3gppRegistration, "ue_id = $1", data, ueId)
	return err
}

func (u *udrPostgres) DeleteSmsfNon3gppRegistration(ctx context.Context, ueId string) error {
	return u.deleteOne(ctx, tableSmsfNon3gppRegistration, "ue_id = $1", ueId)
}

func (u *udrPostgres) GetAuthenticationSubscription(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableAuthenticationSubscription, "ue_id = $1", ueId)
}

func (u *udrPostgres) PatchAuthenticationSubscription(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return u.patchOne(ctx, tableAuthenticationSubscription, "ue_id = $1", patch, ueId)
}

func (u *udrPostgres) GetAuthenticationStatus(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableAuthenticationStatus, "ue_id = $1", ueId)
}

func (u *udrPostgres) PutAuthenticationStatus(ctx context.Context, ueId string, data db.Document) error {
	_, err := u.putOne(ctx, tableAuthenticationStatus, "ue_id = $1", data, ueId)
	return err
}

func (u *udrPostgres) GetAuthenticationSoR(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableAuthenticationSoR, "ue_id = $1", ueId)
}

func (u *udrPostgres) PutAuthenticationSoR(ctx context.Context, ueId string, data db.Document) error {
	_, err := u.putOne(ctx, tableAuthenticationSoR, "ue_id = $1", data, ueId)
	return err
}

func (u *udrPostgres) GetAmData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return u.getOne(ctx, tableAmData, "ue_id = $1 AND serving_plmn_id = $2", ueId, servingPlmnId)
}

func (u *udrPostgres) GetSmfSelectionData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return u.getOne(ctx, tableSmfSelectionData, "ue_id = $1 AND serving_plmn_id = $2", ueId, servingPlmnId)
}

func (u *udrPostgres) GetSmsData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return u.getOne(ctx, tableSmsData, "ue_id = $1 AND serving_plmn_id = $2", ueId, servingPlmnId)
}

func (u *udrPostgres) GetSmsMngData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return u.getOne(ctx, tableSmsMngData, "ue_id = $1 AND serving_plmn_id = $2", ueId, servingPlmnId)
}

func (u *udrPostgres) GetTraceData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return u.getOne(ctx, tableTraceData, "ue_id = $1 AND serving_plmn_id = $2", ueId, servingPlmnId)
}

func (u *udrPostgres) GetSharedData(ctx context.Context, sharedDataId string) (db.Document, error) {
	return u.getOne(ctx, tableSharedData, "shared_data_id = $1", sharedDataId)
}

func (u *udrPostgres) GetOdbData(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableOdbData, "ue_id = $1", ueId)
}

func (u *udrPostgres) GetEeProfileData(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableEeProfileData, "ue_id = $1", ueId)
}

func (u *udrPostgres) GetOperatorSpecificData(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableOperatorSpecificData, "ue_id = $1", ueId)
}

func (u *udrPostgres) PatchOperatorSpecificData(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return u.patchOne(ctx, tableOperatorSpecificData, "ue_id = $1", patch, ueId)
}

func (u *udrPostgres) GetPpData(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tablePpData, "ue_id = $1", ueId)
}

func (u *udrPostgres) PatchPpData(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return u.patchOne(ctx, tablePpData, "ue_id = $1", patch, ueId)
}

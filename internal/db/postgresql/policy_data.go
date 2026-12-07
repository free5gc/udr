package postgresql

import (
	"context"

	"github.com/free5gc/udr/internal/db"
)

func (u *udrPostgres) GetBdtData(ctx context.Context, bdtReferenceId string) (db.Document, error) {
	return u.getOne(ctx, tableBdtData, "bdt_reference_id = $1", bdtReferenceId)
}

func (u *udrPostgres) PutBdtData(ctx context.Context, bdtReferenceId string, data db.Document) (bool, error) {
	return u.putOne(ctx, tableBdtData, "bdt_reference_id = $1", data, bdtReferenceId)
}

func (u *udrPostgres) DeleteBdtData(ctx context.Context, bdtReferenceId string) error {
	return u.deleteOne(ctx, tableBdtData, "bdt_reference_id = $1", bdtReferenceId)
}

func (u *udrPostgres) ListBdtData(ctx context.Context) ([]db.Document, error) {
	return u.list(ctx, tableBdtData, "true")
}

func (u *udrPostgres) GetPlmnUePolicySet(ctx context.Context, plmnId string) (db.Document, error) {
	return u.getOne(ctx, tablePlmnUePolicySet, "plmn_id = $1", plmnId)
}

func (u *udrPostgres) GetSponsorConnectivityData(ctx context.Context, sponsorId string) (db.Document, error) {
	return u.getOne(ctx, tableSponsorConnectivityData, "sponsor_id = $1", sponsorId)
}

func (u *udrPostgres) GetUeAmPolicyData(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableUeAmPolicyData, "ue_id = $1", ueId)
}

func (u *udrPostgres) GetUeSmPolicyData(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableUeSmPolicyData, "ue_id = $1", ueId)
}

func (u *udrPostgres) GetUeOperatorSpecificData(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableUeOperatorSpecificData, "ue_id = $1", ueId)
}

func (u *udrPostgres) PutUeOperatorSpecificData(ctx context.Context, ueId string, data db.Document) error {
	_, err := u.putOne(ctx, tableUeOperatorSpecificData, "ue_id = $1", data, ueId)
	return err
}

func (u *udrPostgres) GetUsageMonData(ctx context.Context, ueId string, usageMonId string) (db.Document, error) {
	return u.getOne(ctx, tableUsageMonData, "ue_id = $1 AND usage_mon_id = $2", ueId, usageMonId)
}

func (u *udrPostgres) PutUsageMonData(ctx context.Context, ueId string, usageMonId string, data db.Document) error {
	_, err := u.putOne(ctx, tableUsageMonData, "ue_id = $1 AND usage_mon_id = $2", data, ueId, usageMonId)
	return err
}

func (u *udrPostgres) DeleteUsageMonData(ctx context.Context, ueId string, usageMonId string) error {
	return u.deleteOne(ctx, tableUsageMonData, "ue_id = $1 AND usage_mon_id = $2", ueId, usageMonId)
}

func (u *udrPostgres) GetUePolicySet(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableUePolicySet, "ue_id = $1", ueId)
}

func (u *udrPostgres) PutUePolicySet(ctx context.Context, ueId string, data db.Document) (bool, error) {
	return u.putOne(ctx, tableUePolicySet, "ue_id = $1", data, ueId)
}

func (u *udrPostgres) MergePatchUePolicySet(ctx context.Context, ueId string, patch db.Document) error {
	return u.mergePatch(ctx, tableUePolicySet, "ue_id = $1", patch, ueId)
}

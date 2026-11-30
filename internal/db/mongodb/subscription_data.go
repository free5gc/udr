package mongodb

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/util/mongoapi"
)

func (u *udrMongo) GetAmf3gppRegistration(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collAmf3gppRegistration, bson.M{"ueId": ueId})
}

func (u *udrMongo) PutAmf3gppRegistration(ctx context.Context, ueId string, data db.Document) error {
	_, err := mongoapi.RestfulAPIPutOne(collAmf3gppRegistration, bson.M{"ueId": ueId}, data)
	return err
}

func (u *udrMongo) PatchAmf3gppRegistration(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return patchOne(collAmf3gppRegistration, bson.M{"ueId": ueId}, patch)
}

func (u *udrMongo) GetAmfNon3gppRegistration(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collAmfNon3gppRegistration, bson.M{"ueId": ueId})
}

func (u *udrMongo) PutAmfNon3gppRegistration(ctx context.Context, ueId string, data db.Document) error {
	_, err := mongoapi.RestfulAPIPutOne(collAmfNon3gppRegistration, bson.M{"ueId": ueId}, data)
	return err
}

func (u *udrMongo) PatchAmfNon3gppRegistration(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return patchOne(collAmfNon3gppRegistration, bson.M{"ueId": ueId}, patch)
}

func (u *udrMongo) GetSmfRegistration(ctx context.Context, ueId string, pduSessionId int32) (db.Document, error) {
	return getOne(collSmfRegistration, bson.M{"ueId": ueId, "pduSessionId": pduSessionId})
}

func (u *udrMongo) PutSmfRegistration(
	ctx context.Context, ueId string, pduSessionId int32, data db.Document,
) (bool, error) {
	return mongoapi.RestfulAPIPutOne(collSmfRegistration, bson.M{"ueId": ueId, "pduSessionId": pduSessionId}, data)
}

func (u *udrMongo) DeleteSmfRegistration(ctx context.Context, ueId string, pduSessionId int32) error {
	return mongoapi.RestfulAPIDeleteOne(collSmfRegistration, bson.M{"ueId": ueId, "pduSessionId": pduSessionId})
}

func (u *udrMongo) GetSmsf3gppRegistration(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collSmsf3gppRegistration, bson.M{"ueId": ueId})
}

func (u *udrMongo) PutSmsf3gppRegistration(ctx context.Context, ueId string, data db.Document) error {
	_, err := mongoapi.RestfulAPIPutOne(collSmsf3gppRegistration, bson.M{"ueId": ueId}, data)
	return err
}

func (u *udrMongo) DeleteSmsf3gppRegistration(ctx context.Context, ueId string) error {
	return mongoapi.RestfulAPIDeleteOne(collSmsf3gppRegistration, bson.M{"ueId": ueId})
}

func (u *udrMongo) GetSmsfNon3gppRegistration(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collSmsfNon3gppRegistration, bson.M{"ueId": ueId})
}

func (u *udrMongo) PutSmsfNon3gppRegistration(ctx context.Context, ueId string, data db.Document) error {
	_, err := mongoapi.RestfulAPIPutOne(collSmsfNon3gppRegistration, bson.M{"ueId": ueId}, data)
	return err
}

func (u *udrMongo) DeleteSmsfNon3gppRegistration(ctx context.Context, ueId string) error {
	return mongoapi.RestfulAPIDeleteOne(collSmsfNon3gppRegistration, bson.M{"ueId": ueId})
}

func (u *udrMongo) GetAuthenticationSubscription(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collAuthenticationSubscription, bson.M{"ueId": ueId})
}

func (u *udrMongo) PatchAuthenticationSubscription(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return patchOne(collAuthenticationSubscription, bson.M{"ueId": ueId}, patch)
}

func (u *udrMongo) GetAuthenticationStatus(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collAuthenticationStatus, bson.M{"ueId": ueId})
}

func (u *udrMongo) PutAuthenticationStatus(ctx context.Context, ueId string, data db.Document) error {
	_, err := mongoapi.RestfulAPIPutOne(collAuthenticationStatus, bson.M{"ueId": ueId}, data)
	return err
}

func (u *udrMongo) GetAuthenticationSoR(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collAuthenticationSoR, bson.M{"ueId": ueId})
}

func (u *udrMongo) PutAuthenticationSoR(ctx context.Context, ueId string, data db.Document) error {
	_, err := mongoapi.RestfulAPIPutOne(collAuthenticationSoR, bson.M{"ueId": ueId}, data)
	return err
}

func (u *udrMongo) GetAmData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return getOne(collAmData, bson.M{"ueId": ueId, "servingPlmnId": servingPlmnId})
}

func (u *udrMongo) GetSmfSelectionData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return getOne(collSmfSelectionData, bson.M{"ueId": ueId, "servingPlmnId": servingPlmnId})
}

func (u *udrMongo) GetSmsData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return getOne(collSmsData, bson.M{"ueId": ueId, "servingPlmnId": servingPlmnId})
}

func (u *udrMongo) GetSmsMngData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return getOne(collSmsMngData, bson.M{"ueId": ueId, "servingPlmnId": servingPlmnId})
}

func (u *udrMongo) GetTraceData(ctx context.Context, ueId string, servingPlmnId string) (db.Document, error) {
	return getOne(collTraceData, bson.M{"ueId": ueId, "servingPlmnId": servingPlmnId})
}

func (u *udrMongo) GetSharedData(ctx context.Context, sharedDataId string) (db.Document, error) {
	return getOne(collSharedData, bson.M{"sharedDataId": sharedDataId})
}

func (u *udrMongo) GetOdbData(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collOdbData, bson.M{"ueId": ueId})
}

func (u *udrMongo) GetEeProfileData(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collEeProfileData, bson.M{"ueId": ueId})
}

func (u *udrMongo) GetOperatorSpecificData(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collOperatorSpecificData, bson.M{"ueId": ueId})
}

func (u *udrMongo) PatchOperatorSpecificData(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return patchOne(collOperatorSpecificData, bson.M{"ueId": ueId}, patch)
}

func (u *udrMongo) GetPpData(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collPpData, bson.M{"ueId": ueId})
}

func (u *udrMongo) PatchPpData(
	ctx context.Context, ueId string, patch []models.PatchItem,
) (db.Document, db.Document, error) {
	return patchOne(collPpData, bson.M{"ueId": ueId}, patch)
}

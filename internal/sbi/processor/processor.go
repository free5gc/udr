package processor

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/openapi"
	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/internal/logger"
	"github.com/free5gc/udr/internal/util"
	"github.com/free5gc/udr/pkg/app"
	"github.com/free5gc/util/metrics/sbi"
)

type Processor struct {
	app.App
	db db.UdrDbOperation
}

func NewProcessor(udr app.App, database db.UdrDbOperation) *Processor {
	return &Processor{App: udr, db: database}
}

// dbResult keeps the existing HTTP error mapping at the processor boundary.
func dbResult(data db.Document, err error) (db.Document, *models.ProblemDetails) {
	if errors.Is(err, db.ErrNotFound) {
		return nil, util.ProblemDetailsNotFound("DATA_NOT_FOUND")
	}
	if err != nil {
		return nil, openapi.ProblemDetailsSystemFailure(err.Error())
	}
	return data, nil
}

func logDeleteError(err error) {
	if err != nil {
		logger.DataRepoLog.Errorf("deleteDataFromDB: %+v", err)
	}
}

// TS 29.505 PATCH response tables require a pointer for each protected attribute.
func subscriptionPatchError(c *gin.Context, err error) {
	var pd *models.ProblemDetails
	switch {
	case errors.Is(err, db.ErrKeyChange):
		pd = util.ProblemDetailsKeyChange("/ueId")
	case errors.Is(err, db.ErrInvalidPatch):
		pd = &models.ProblemDetails{Status: http.StatusUnprocessableEntity, Cause: "UNPROCESSABLE_REQUEST"}
	case errors.Is(err, db.ErrNotFound):
		pd = util.ProblemDetailsNotFound("DATA_NOT_FOUND")
	default:
		pd = util.ProblemDetailsSystemFailure("Failed to modify resource")
	}
	c.Set(sbi.IN_PB_DETAILS_CTX_STR, pd.Cause)
	util.GinProblemJson(c, pd)
}
